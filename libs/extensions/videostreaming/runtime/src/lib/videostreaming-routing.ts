import { Route } from '@angular/router';

// Space-scoped pages (mounted under space/:spaceType/:spaceID):
//   channels  ──Add──▶  new-channel  ──verified──▶  channel/:channelID
//      ▲                    │ Cancel                     │ Delete
//      └────────────────────┴────────────────────────────┘
export const videostreamingRoutes: Route[] = [
  {
    path: 'channels',
    data: { title: 'Streaming channels' },
    loadComponent: () =>
      import('./pages/channels/channels-page.component').then(
        (m) => m.ChannelsPageComponent,
      ),
  },
  {
    path: 'new-channel',
    data: { title: 'Add a YouTube channel' },
    loadComponent: () =>
      import('./pages/new-channel/new-channel-page.component').then(
        (m) => m.NewChannelPageComponent,
      ),
  },
  {
    path: 'channel/:channelID',
    data: { title: 'Channel' },
    loadComponent: () =>
      import('./pages/channel/channel-page.component').then(
        (m) => m.ChannelPageComponent,
      ),
  },
];
