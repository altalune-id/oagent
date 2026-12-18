import { Code, ConnectError } from '@connectrpc/connect';
import { useToast } from '#base/components/ui/toast';
import { useErrorMessage } from '#base/composables/useErrorMessage';
import { endSupport } from '~/components/support/useSupport';
import { isPerson } from '~/lib/auth/person';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';

// useActiveOrg switches a person's session to the org they open, before its pages load, ending a support session for another org first.
export function useActiveOrg() {
  const auth = useAuthStore();
  const orgs = useOrgsStore();

  async function cached(slug: string) {
    await orgs.ensureLoaded();
    if (!orgs.bySlug(slug)) {
      await orgs.load();
    }
    return orgs.bySlug(slug);
  }

  async function enter(slug: string): Promise<void> {
    await auth.load();
    if (auth.me?.support && auth.me.support.orgSlug !== slug) {
      try {
        await endSupport();
      } catch (e) {
        useToast().push('error', useErrorMessage()(e, 'error.support_exit').message);
        return;
      }
    }
    const me = auth.me;
    if (!me || !isPerson(me) || me.activeOrgSlug === slug) {
      return;
    }
    const org = await cached(slug);
    if (!org) {
      return;
    }
    try {
      await auth.setActiveOrg(org.id);
    } catch (e) {
      if (!(e instanceof ConnectError && e.code === Code.NotFound)) {
        throw e;
      }
      await orgs.load();
    }
  }

  return { enter };
}
