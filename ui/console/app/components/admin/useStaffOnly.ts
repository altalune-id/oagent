import { useAuthStore } from '~/stores/auth';

// useStaffOnly sends anyone but staff home and reports whether the page may render; the server refuses them with SUP004 anyway.
export async function useStaffOnly(): Promise<boolean> {
  const auth = useAuthStore();
  await auth.load();
  if (auth.me?.staff) {
    return true;
  }
  await navigateTo('/', { replace: true });
  return false;
}
