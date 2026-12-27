/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { ApiKeysRouteSwitchDialog } from '@/features/keys/components/api-keys-route-switch-dialog'

import { UsersDeleteDialog } from './components/users-delete-dialog'
import { UsersMutateDrawer } from './components/users-mutate-drawer'
import { UsersPrimaryButtons } from './components/users-primary-buttons'
import { UsersProvider, useUsers } from './components/users-provider'
import { UsersTable } from './components/users-table'
import { UserQuotaHistoryDrawer } from './quota-history/user-quota-history-drawer'
import { UserRouteAccessDrawer } from './route-access/user-route-access-drawer'
import { UserRouteRatiosDrawer } from './route-ratios/user-route-ratios-drawer'

function UsersContent() {
  const { t } = useTranslation()
  const { open, setOpen, currentRow } = useUsers()

  return (
    <>
      <SectionPageLayout fixedContent>
        <SectionPageLayout.Title>{t('Users')}</SectionPageLayout.Title>
        <SectionPageLayout.Actions>
          <UsersPrimaryButtons />
        </SectionPageLayout.Actions>
        <SectionPageLayout.Content>
          <UsersTable />
        </SectionPageLayout.Content>
      </SectionPageLayout>

      <UsersMutateDrawer
        open={open === 'create' || open === 'update'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        currentRow={open === 'update' ? currentRow || undefined : undefined}
      />
      <UsersDeleteDialog />
      <ApiKeysRouteSwitchDialog
        open={open === 'api-keys'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        user={open === 'api-keys' ? currentRow : null}
      />
      <UserRouteRatiosDrawer
        open={open === 'route-ratios'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        user={open === 'route-ratios' ? currentRow : null}
      />
      <UserRouteAccessDrawer
        open={open === 'route-access'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        user={open === 'route-access' ? currentRow : null}
      />
      <UserQuotaHistoryDrawer
        open={open === 'quota-history'}
        onOpenChange={(isOpen) => !isOpen && setOpen(null)}
        scope='admin'
        user={open === 'quota-history' ? currentRow : null}
      />
    </>
  )
}

export function Users() {
  return (
    <UsersProvider>
      <UsersContent />
    </UsersProvider>
  )
}
