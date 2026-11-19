import { ActivatedRoute } from '@angular/router';

/** A route param from this route or any parent (space/:spaceType/:spaceID). */
export function routeParam(
  route: ActivatedRoute,
  name: string,
): string | undefined {
  for (const r of route.snapshot.pathFromRoot) {
    const v = r.paramMap.get(name);
    if (v) return v;
  }
  return undefined;
}
