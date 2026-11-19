import { HttpParams } from '@angular/common/http';
import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { vi } from 'vitest';
import { chID, httpError } from '../../testing/helpers';
import {
  VideostreamingApiService,
  errorCode,
  errorMessage,
} from './videostreaming-api.service';

describe('VideostreamingApiService', () => {
  const get = vi.fn();
  const post = vi.fn();
  let api: VideostreamingApiService;

  beforeEach(() => {
    get.mockReset();
    post.mockReset();
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { get, post } }],
    });
    api = TestBed.inject(VideostreamingApiService);
  });

  it('reads my channels, a channel', async () => {
    get.mockReturnValueOnce(of({ channels: [{ channelID: chID }] }));
    expect(await api.myChannels()).toEqual([{ channelID: chID }]);
    expect(get).toHaveBeenCalledWith('videostreaming/my_channels', undefined);
    get.mockReturnValueOnce(of({ channel: { channelID: chID } }));
    expect((await api.channel(chID)).channelID).toBe(chID);
    const params = get.mock.calls[1][1] as HttpParams;
    expect(get.mock.calls[1][0]).toBe('videostreaming/channel');
    expect(params.get('channelID')).toBe(chID);
  });

  it('posts every command to its route', async () => {
    post.mockImplementation(() =>
      of({
        claim: { code: 'c' },
        channel: { channelID: chID },
        destination: { id: 'd' },
        background: { id: 'b' },
      }),
    );
    expect((await api.claim('@x')).code).toBe('c');
    expect((await api.verify(chID)).channelID).toBe(chID);
    expect(
      (
        await api.saveDestination({
          channelID: chID,
          orientation: 'portrait',
          ingestURL: 'u',
          key: 'k',
        })
      ).id,
    ).toBe('d');
    expect((await api.addBackground(chID, 'm', 't')).id).toBe('b');
    await api.deleteChannel(chID);
    await api.linkSpace(chID, 's');
    await api.unlinkSpace(chID, 's');
    await api.forgetDestination(chID, 'd');
    await api.deleteBackground(chID, 'b');
    await api.setDefaults(chID, { verticalByDefault: true });
    expect(post.mock.calls.map((c) => c[0])).toEqual([
      'videostreaming/claim_channel',
      'videostreaming/verify_channel',
      'videostreaming/save_stream_destination',
      'videostreaming/add_background',
      'videostreaming/delete_channel',
      'videostreaming/link_space',
      'videostreaming/unlink_space',
      'videostreaming/forget_stream_destination',
      'videostreaming/delete_background',
      'videostreaming/set_channel_defaults',
    ]);
    expect(post.mock.calls[9][1]).toEqual({
      channelID: chID,
      verticalByDefault: true,
    });
  });

  it('maps error codes to fixed messages', () => {
    expect(errorCode(httpError('claim_expired'))).toBe('claim_expired');
    expect(errorMessage(httpError('claim_expired'))).toContain('expired');
    expect(errorMessage(httpError('something_new'))).toContain('Try again');
    expect(errorCode(httpError(undefined as unknown as string))).toBe(
      'unavailable',
    );
    expect(errorCode(new Error('x'))).toBe('unavailable');
  });
});
