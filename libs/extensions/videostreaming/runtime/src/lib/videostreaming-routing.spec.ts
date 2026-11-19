import { videostreamingRoutes } from './videostreaming-routing';

describe('videostreamingRoutes', () => {
  it('lazy-loads every route via loadComponent', () => {
    for (const route of videostreamingRoutes) {
      expect(typeof route.loadComponent).toBe('function');
    }
  });
});
