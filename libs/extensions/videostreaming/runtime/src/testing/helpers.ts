import { HttpErrorResponse } from '@angular/common/http';
import { Provider } from '@angular/core';
import { ActivatedRoute, convertToParamMap } from '@angular/router';
import { AlertController } from '@ionic/angular';
import { vi } from 'vitest';
import { VideostreamingApiService } from '../lib/services/videostreaming-api.service';
import { IChannelView } from '../lib/services/videostreaming.models';

export const chID = 'UCa1B2c3D4e5F6g7H8i9J0kL';

export function httpError(code: string, status = 409): HttpErrorResponse {
  return new HttpErrorResponse({ status, error: { error: code } });
}

export type FakeApi = {
  [K in keyof VideostreamingApiService]: ReturnType<typeof vi.fn>;
};

export function fakeApi(): FakeApi {
  return {
    myChannels: vi.fn().mockResolvedValue([]),
    channel: vi.fn(),
    claim: vi.fn(),
    verify: vi.fn(),
    deleteChannel: vi.fn().mockResolvedValue(undefined),
    linkSpace: vi.fn().mockResolvedValue(undefined),
    unlinkSpace: vi.fn().mockResolvedValue(undefined),
    saveDestination: vi.fn(),
    forgetDestination: vi.fn().mockResolvedValue(undefined),
    addBackground: vi.fn(),
    deleteBackground: vi.fn().mockResolvedValue(undefined),
    setDefaults: vi.fn().mockResolvedValue(undefined),
  } as unknown as FakeApi;
}

/** An AlertController whose alerts dismiss with the given role. */
export function fakeAlerts(role: () => string): {
  provider: Provider;
  create: ReturnType<typeof vi.fn>;
} {
  const create = vi.fn().mockImplementation(async () => ({
    present: vi.fn().mockResolvedValue(undefined),
    onDidDismiss: vi.fn().mockImplementation(async () => ({ role: role() })),
  }));
  return {
    provider: { provide: AlertController, useValue: { create } },
    create,
  };
}

/** An ActivatedRoute under space/family/sp_1 with the given params. */
export function routeWith(
  params: Record<string, string> = {},
  query: Record<string, string> = {},
): Provider {
  const parent = {
    paramMap: convertToParamMap({ spaceType: 'family', spaceID: 'sp_1' }),
  };
  const self = {
    paramMap: convertToParamMap(params),
    queryParamMap: convertToParamMap(query),
  };
  return {
    provide: ActivatedRoute,
    useValue: { snapshot: { ...self, pathFromRoot: [parent, self] } },
  };
}

export function channel(over: Partial<IChannelView> = {}): IChannelView {
  return {
    platform: 'youtube',
    channelID: chID,
    title: 'Alex Live',
    handle: '@alexlive',
    status: 'verified',
    ownerUserIDs: ['u'],
    spaces: [],
    destinations: [],
    backgrounds: [],
    presets: [
      {
        id: 'sunrise-soft',
        title: 'Sunrise soft',
        landscapeURL: 'l',
        portraitURL: 'p',
        preset: true,
      },
    ],
    default: { preset: 'sunrise-soft' },
    verticalByDefault: false,
    defaultDestinations: {},
    ...over,
  };
}

export const flush = () => new Promise((r) => setTimeout(r, 0));
