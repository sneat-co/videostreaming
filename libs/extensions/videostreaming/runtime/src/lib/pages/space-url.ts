import { ActivatedRoute } from '@angular/router';
import { routeParam } from './route-params';

/** The URL of a page of the current Space, for back buttons:
 * /space/{spaceType}/{spaceID}/{page}. */
export function spacePageUrl(route: ActivatedRoute, page = ''): string {
  const base = `/space/${routeParam(route, 'spaceType') ?? ''}/${routeParam(route, 'spaceID') ?? ''}`;
  return page ? `${base}/${page}` : base;
}
