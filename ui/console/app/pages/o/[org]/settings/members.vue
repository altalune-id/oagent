<script setup lang="ts">
import AppButton from '#base/components/ui/AppButton.vue';
import LoadError from '#base/components/ui/LoadError.vue';
import LoadingStatus from '#base/components/ui/LoadingStatus.vue';
import PageHeader from '#base/components/ui/PageHeader.vue';
import SavedNote from '#base/components/ui/SavedNote.vue';
import { useDates } from '#base/composables/useDates';
import InviteModal from '~/components/member/invite/InviteModal.vue';
import PendingInvites from '~/components/member/invite/PendingInvites.vue';
import { useInvite } from '~/components/member/invite/useInvite';
import MemberList from '~/components/member/MemberList.vue';
import { useMembers } from '~/components/member/useMembers';
import { useOrgsStore } from '~/stores/orgs';

const route = useRoute();
const { t } = useI18n();
const { moment } = useDates();
const orgs = useOrgsStore();
await orgs.ensureLoaded();
const org = computed(() => orgs.bySlug(route.params.org as string));
const members = useMembers(org.value?.id ?? '');
const { rows, canLeave, loading, loadError, busy, error, confirming, confirmMessage, roleNames } = members;
const invite = useInvite(org.value?.id ?? '', members.viewer, members.custom);
const {
  pending,
  drafts,
  canInvite,
  roles: inviteRoles,
  modalOpen,
  email: inviteEmail,
  role: inviteRole,
  busy: inviteBusy,
  error: inviteError,
  fieldErrors: inviteFieldErrors,
  sent,
  sentMessage,
  rowLink,
  notice: inviteNotice,
  confirming: inviteConfirming,
  confirmMessage: inviteConfirmMessage,
  loading: inviteLoading,
  loadError: inviteLoadError,
} = invite;

const labels = computed(() => ({
  caption: t('members.title'),
  member: t('members.col_member'),
  role: t('members.col_role'),
  you: t('members.you'),
  owner: t('members.role_owner'),
  admin: t('members.role_admin'),
  memberRole: t('members.role_member'),
  remove: t('members.remove'),
  actions: t('members.actions_for', { name: '{name}' }),
  actionsColumn: t('members.col_actions'),
  leave: t('members.leave'),
  cancel: t('common.cancel'),
  removeTitle: t('members.remove_title'),
  leaveTitle: t('members.leave_title'),
  roleTitle: t('members.role_title'),
  changeRole: t('members.change_role'),
  empty: t('members.empty'),
  builtin: t('members.roles_builtin'),
  custom: t('members.roles_custom'),
}));

const roleLabels = computed(() => ({ owner: t('members.role_owner'), admin: t('members.role_admin'), member: t('members.role_member') }));
const modalLabels = computed(() => ({
  title: t('invites.invite'),
  email: t('invites.col_email'),
  role: t('members.col_role'),
  ...roleLabels.value,
  send: t('invites.send'),
  cancel: t('common.cancel'),
  done: t('invites.done'),
  linkHint: t('invites.link_hint'),
  copy: t('invites.copy'),
  builtin: t('members.roles_builtin'),
  custom: t('members.roles_custom'),
}));
const inviteLabels = computed(() => ({
  title: t('invites.title'),
  actionsColumn: t('invites.col_actions'),
  actionsFor: t('members.actions_for', { name: '{name}' }),
  draftsTitle: t('invites.drafts_title'),
  draftsHint: t('invites.drafts_hint'),
  email: t('invites.col_email'),
  role: t('members.col_role'),
  status: t('invites.col_status'),
  invitedBy: t('invites.col_invited_by'),
  expires: t('invites.col_expires'),
  pending: t('invites.status_pending'),
  expired: t('invites.status_expired'),
  ...roleLabels.value,
  resend: t('invites.resend'),
  revoke: t('invites.revoke'),
  revokeTitle: t('invites.revoke_title'),
  confirmDraft: t('invites.confirm_draft'),
  discard: t('invites.discard'),
  cancel: t('common.cancel'),
  newLink: t('invites.new_link'),
  copy: t('invites.copy'),
}));

async function load() {
  await members.load();
  if (canInvite.value) {
    await invite.load();
  }
}
void load();

useHead({ title: () => `${org.value?.name ?? t('org.title')} · ${t('members.title')} · OAgent` });
</script>

<template>
  <div v-if="org" class="flex flex-col gap-5">
    <PageHeader :title="t('members.title')" :description="t('members.subtitle')">
      <template v-if="canInvite" #actions>
        <AppButton size="sm" @click="invite.open">
          <Icon name="lucide:user-plus" size="16" class="shrink-0" aria-hidden="true" />
          {{ t('invites.invite') }}
        </AppButton>
      </template>
    </PageHeader>
    <LoadError v-if="loadError" :error="loadError" :busy="loading" :retry-label="t('common.retry')" @retry="load" />
    <LoadingStatus v-else-if="loading" :label="t('common.loading')" />
    <MemberList
      v-else
      :rows="rows"
      :can-leave="canLeave"
      :busy="busy"
      :error="error"
      :confirming="confirming"
      :confirm-message="confirmMessage"
      :labels="labels"
      :role-names="roleNames"
      @role="members.askRole"
      @remove="members.askRemove"
      @leave="members.askLeave"
      @confirm="members.confirm"
      @cancel="members.cancel"
    />
    <SavedNote v-if="inviteNotice" :label="inviteNotice" />
    <LoadError v-if="canInvite && inviteLoadError" :error="inviteLoadError" :busy="inviteLoading" :retry-label="t('common.retry')" @retry="invite.load()" />
    <PendingInvites
      v-else-if="canInvite"
      :pending="pending"
      :drafts="drafts"
      :can-manage="canInvite"
      :busy="inviteBusy"
      :error="modalOpen ? null : inviteError"
      :row-link="rowLink"
      :confirming="inviteConfirming"
      :confirm-message="inviteConfirmMessage"
      :labels="inviteLabels"
      :role-names="roleNames"
      :moment="moment"
      @resend="invite.resend"
      @revoke="invite.askRevoke"
      @confirm-draft="invite.confirmDraft"
      @discard="invite.discardDraft"
      @confirm="invite.confirm"
      @cancel="invite.cancel"
    />
    <InviteModal
      v-model:email="inviteEmail"
      v-model:role="inviteRole"
      :open="modalOpen"
      :roles="inviteRoles"
      :busy="inviteBusy"
      :error="inviteError"
      :field-errors="inviteFieldErrors"
      :sent-link="sent?.link ?? ''"
      :sent-message="sentMessage"
      :labels="modalLabels"
      :role-names="roleNames"
      @submit="invite.submit"
      @close="invite.close"
    />
  </div>
</template>
