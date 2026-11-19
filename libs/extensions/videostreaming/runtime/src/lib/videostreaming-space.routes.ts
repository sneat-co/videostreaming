import { Route } from '@angular/router';
import { SpaceComponentBaseParams } from '@sneat/space-components';
import { VideostreamingSpaceMenuComponent } from './space-menu/videostreaming-space-menu.component';
import { videostreamingRoutes } from './videostreaming-routing';

export const videostreamingSpaceRoutes: Route[] = [
  {
    path: '',
    providers: [SpaceComponentBaseParams],
    children: [
      {
        path: '',
        component: VideostreamingSpaceMenuComponent,
        outlet: 'menu',
      },
      {
        path: '',
        pathMatch: 'full',
        redirectTo: 'channels',
      },
      ...videostreamingRoutes,
    ],
  },
];
