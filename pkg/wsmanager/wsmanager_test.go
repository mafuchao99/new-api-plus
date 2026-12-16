package wsmanager

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterAndCloseChannel(t *testing.T) {
	var closed1, closed2 atomic.Int32
	var gotReason string
	unreg1 := Register(701, KindResponses, func(reason string) {
		closed1.Add(1)
		gotReason = reason
	})
	defer unreg1()

	unreg2 := Register(702, KindRealtime, func(string) {
		closed2.Add(1)
	})
	defer unreg2()

	assert.Equal(t, 1, CloseChannel(701, "disabled"))
	assert.Equal(t, int32(1), closed1.Load())
	assert.Equal(t, "disabled", gotReason)
	assert.Equal(t, int32(0), closed2.Load())

	// Second close on already-removed entry is a no-op.
	assert.Equal(t, 0, CloseChannel(701, "again"))
	assert.Equal(t, int32(1), closed1.Load())

	// Unregistering prevents later close.
	unreg2()
	assert.Equal(t, 0, CloseChannel(702, "disabled"))
	assert.Equal(t, int32(0), closed2.Load())
}

func TestReceiveChannelCloseEventsIgnoresSelfOrigin(t *testing.T) {
	var closed atomic.Int32
	unreg := Register(703, KindResponses, func(string) {
		closed.Add(1)
	})
	defer unreg()

	selfPayload, err := common.Marshal(closeEvent{
		ChannelIDs: []int{703},
		Reason:     "self",
		Origin:     "node-self",
	})
	require.NoError(t, err)

	otherPayload, err := common.Marshal(closeEvent{
		ChannelIDs: []int{703},
		Reason:     "remote",
		Origin:     "node-other",
	})
	require.NoError(t, err)

	ch := make(chan *redis.Message, 2)
	ch <- &redis.Message{Payload: string(selfPayload)}
	ch <- &redis.Message{Payload: string(otherPayload)}
	close(ch)

	receiveChannelCloseEvents(context.Background(), ch, "node-self")
	assert.Equal(t, int32(1), closed.Load())
	assert.Equal(t, "new-api:wsmanager:channel-close:db:3", channelCloseTopic(3))
}
