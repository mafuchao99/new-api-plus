package controller

import (
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/setting/ratio_setting"

	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

func parsePerfMetricsHours(c *gin.Context) int {
	hours := 24
	if rawHours := c.Query("hours"); rawHours != "" {
		if parsed, err := strconv.Atoi(rawHours); err == nil {
			hours = parsed
		}
	}
	return hours
}

func GetPerfMetricsSummary(c *gin.Context) {
	hours := parsePerfMetricsHours(c)

	activeGroups := append(lo.Keys(ratio_setting.GetGroupRatioCopy()), "auto")
	result, err := perfmetrics.QuerySummaryAll(hours, activeGroups)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func GetPerfMetrics(c *gin.Context) {
	modelName := c.Query("model")
	if modelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "model is required",
		})
		return
	}

	hours := parsePerfMetricsHours(c)

	result, err := perfmetrics.Query(perfmetrics.QueryParams{
		Model: modelName,
		Group: c.Query("group"),
		Hours: hours,
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	result.Groups = filterActiveGroups(result.Groups)

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func GetRoutePerfMetricsSummary(c *gin.Context) {
	hours := parsePerfMetricsHours(c)

	lines, err := model.ListEnabledRouteLinesWithBindings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	actor, accessSnapshots, err := resolveRequestRouteLineActor(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	pricings, _, _, _ := getVisiblePricingForRequest(c)
	enabledLines := make([]model.RouteLine, 0, len(lines))
	for _, line := range lines {
		if !model.CanActorSeeRouteLineWithSnapshot(actor, line, accessSnapshots) {
			continue
		}
		enabledLines = append(enabledLines, line)
	}

	sort.Slice(enabledLines, func(i, j int) bool {
		slotSortI, slotSortJ := 9999, 9999
		if enabledLines[i].Slot != nil {
			slotSortI = enabledLines[i].Slot.Sort
		}
		if enabledLines[j].Slot != nil {
			slotSortJ = enabledLines[j].Slot.Sort
		}
		if slotSortI != slotSortJ {
			return slotSortI < slotSortJ
		}
		if enabledLines[i].Sort != enabledLines[j].Sort {
			return enabledLines[i].Sort < enabledLines[j].Sort
		}
		return enabledLines[i].Id < enabledLines[j].Id
	})

	catalog := make([]perfmetrics.RouteCatalogEntry, 0, len(enabledLines))
	for _, line := range enabledLines {
		supportedModels := make(map[string]struct{})
		for _, binding := range line.Bindings {
			if !binding.Enabled || binding.Channel == nil || binding.Channel.Status != common.ChannelStatusEnabled {
				continue
			}
			for _, m := range binding.Channel.GetModels() {
				m = strings.TrimSpace(m)
				if m != "" {
					supportedModels[m] = struct{}{}
				}
			}
		}

		configuredModels := make([]string, 0)
		if len(supportedModels) > 0 {
			for _, pricing := range pricings {
				name := strings.TrimSpace(pricing.ModelName)
				if name == "" {
					continue
				}
				if _, ok := supportedModels[name]; ok {
					configuredModels = append(configuredModels, pricing.ModelName)
					continue
				}
				normalized := ratio_setting.FormatMatchingModelName(name)
				if _, ok := supportedModels[normalized]; ok {
					configuredModels = append(configuredModels, pricing.ModelName)
				}
			}
		}

		catalog = append(catalog, perfmetrics.RouteCatalogEntry{
			RouteLineId:   line.Id,
			RouteLineName: line.Name,
			IsDefault:     routePricingLineIsDefault(line),
			Models:        configuredModels,
		})
	}

	result, err := perfmetrics.QueryRouteSummaryAll(hours, catalog)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func GetModelRoutePerfMetrics(c *gin.Context) {
	modelName := strings.TrimSpace(c.Query("model"))
	if modelName == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"success": false,
			"message": "model is required",
		})
		return
	}

	hours := parsePerfMetricsHours(c)

	visiblePricings, _, _, _ := getVisiblePricingForRequest(c)
	normalizedTarget := ratio_setting.FormatMatchingModelName(modelName)
	modelVisible := false
	for _, pricing := range visiblePricings {
		name := strings.TrimSpace(pricing.ModelName)
		if name == modelName || ratio_setting.FormatMatchingModelName(name) == normalizedTarget {
			modelVisible = true
			break
		}
	}
	if !modelVisible {
		c.JSON(http.StatusOK, gin.H{
			"success": true,
			"data": perfmetrics.ModelRouteQueryResult{
				ModelName: modelName,
				Routes:    []perfmetrics.ModelRouteResult{},
			},
		})
		return
	}

	lines, err := model.ListEnabledRouteLinesWithBindings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	actor, accessSnapshots, err := resolveRequestRouteLineActor(c)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	matchedLines := make([]model.RouteLine, 0)
	for _, line := range lines {
		if !model.CanActorSeeRouteLineWithSnapshot(actor, line, accessSnapshots) {
			continue
		}
		if _, ok := routeLineSupportsPricingModel(line, modelName); !ok {
			continue
		}
		matchedLines = append(matchedLines, line)
	}

	sort.Slice(matchedLines, func(i, j int) bool {
		if matchedLines[i].Sort != matchedLines[j].Sort {
			return matchedLines[i].Sort < matchedLines[j].Sort
		}
		return matchedLines[i].Id < matchedLines[j].Id
	})

	catalog := make([]perfmetrics.RouteCatalogEntry, 0, len(matchedLines))
	for _, line := range matchedLines {
		catalog = append(catalog, perfmetrics.RouteCatalogEntry{
			RouteLineId:   line.Id,
			RouteLineName: line.Name,
			IsDefault:     routePricingLineIsDefault(line),
		})
	}

	result, err := perfmetrics.QueryModelRoutes(modelName, hours, catalog)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    result,
	})
}

func filterActiveGroups(groups []perfmetrics.GroupResult) []perfmetrics.GroupResult {
	activeRatios := ratio_setting.GetGroupRatioCopy()
	return lo.Filter(groups, func(g perfmetrics.GroupResult, _ int) bool {
		_, ok := activeRatios[g.Group]
		return ok || g.Group == "auto"
	})
}
