import { createRoute, lazyRouteComponent } from '@tanstack/react-router';
import { rootRoute } from '@/routes/rootRoute';

export const profileRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/me/profile',
  component: lazyRouteComponent(() => import('@/features/account/ProfilePage'), 'ProfilePage'),
});
