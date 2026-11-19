import { videostreamingRoutes } from './videostreaming-routing';

describe('videostreamingRoutes', () => {
  it('maps channels, new-channel and channel/:channelID', () => {
    expect(videostreamingRoutes.map((r) => r.path)).toEqual([
      'channels',
      'new-channel',
      'channel/:channelID',
    ]);
  });

  it('lazy-loads every page', async () => {
    for (const route of videostreamingRoutes) {
      expect(typeof route.loadComponent).toBe('function');
      expect(
        await (route.loadComponent as () => Promise<unknown>)(),
      ).toBeTruthy();
    }
  });
});
