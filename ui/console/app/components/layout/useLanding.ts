import { useActiveOrg } from '~/composables/useActiveOrg';
import { useAuthStore } from '~/stores/auth';
import { useOrgsStore } from '~/stores/orgs';
import { useProjectsStore } from '~/stores/projects';
import { useRecentStore } from '~/stores/recent';

// useLanding resolves where a signed-in person lands: the last opened org and project, else the first, its overview, onboarding or the org list.
export function useLanding() {
  const orgs = useOrgsStore();
  const projects = useProjectsStore();
  const recent = useRecentStore();
  const auth = useAuthStore();
  const activeOrg = useActiveOrg();

  async function resolve(orgSlug?: string): Promise<string> {
    await auth.load();
    const org = (orgSlug ? orgs.bySlug(orgSlug) : undefined)
      ?? orgs.bySlug(recent.lastOrg())
      ?? orgs.bySlug(auth.me?.activeOrgSlug ?? '')
      ?? orgs.items[0];
    if (!org) {
      const invited = (auth.me?.pendingInviteCount ?? 0) > 0;
      return auth.me?.orgCreation === true || invited ? '/onboarding' : '/orgs';
    }
    await activeOrg.enter(org.slug);
    if (!orgs.bySlug(org.slug)) {
      return `/o/${org.slug}`;
    }
    await projects.ensureLoaded(org.id);
    const list = projects.forOrg(org.id);
    const project = list.find(p => p.slug === recent.lastProject(org.slug)) ?? list[0];
    return project ? `/o/${org.slug}/projects/${project.slug}` : `/o/${org.slug}`;
  }

  return { resolve };
}
