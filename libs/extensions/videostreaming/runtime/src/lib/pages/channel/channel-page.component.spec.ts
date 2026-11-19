import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { SneatUserService } from '@sneat/auth-core';
import { of } from 'rxjs';
import { vi } from 'vitest';
import { BACKGROUND_UPLOADER } from '../../services/background-uploader';
import { VideostreamingApiService } from '../../services/videostreaming-api.service';
import {
  FakeApi,
  channel,
  chID,
  fakeAlerts,
  fakeApi,
  flush,
  httpError,
  routeWith,
} from '../../../testing/helpers';
import { ChannelPageComponent } from './channel-page.component';

describe('ChannelPageComponent', () => {
  let api: FakeApi;
  let role = 'destructive';

  const setup = () => {
    api = fakeApi();
    TestBed.configureTestingModule({
      imports: [ChannelPageComponent],
      providers: [
        provideRouter([]),
        { provide: VideostreamingApiService, useValue: api },
        { provide: BACKGROUND_UPLOADER, useValue: { upload: vi.fn() } },
        routeWith({ channelID: chID }),
        fakeAlerts(() => role).provider,
        {
          provide: SneatUserService,
          useValue: {
            userState: of({
              record: { spaces: { sp_2: { title: 'Team' }, sp_3: {} } },
            }),
          },
        },
      ],
    });
    return vi
      .spyOn(TestBed.inject(Router), 'navigateByUrl')
      .mockResolvedValue(true);
  };

  const render = async () => {
    const fixture = TestBed.createComponent(ChannelPageComponent);
    fixture.detectChanges();
    await flush();
    fixture.detectChanges();
    return {
      fixture,
      page: fixture.componentInstance,
      el: fixture.nativeElement as HTMLElement,
    };
  };

  it('loads from :channelID and shows the cards; links this Space', async () => {
    setup();
    api.channel.mockResolvedValue(channel());
    const { fixture, page, el } = await render();
    expect(api.channel).toHaveBeenCalledWith(chID);
    expect(el.textContent).toContain('Alex Live');
    expect(el.querySelector('videostreaming-destinations-card')).toBeTruthy();
    expect(el.querySelector('videostreaming-backgrounds-card')).toBeTruthy();
    expect(el.querySelector('[data-test=no-spaces]')).toBeTruthy();
    api.channel.mockResolvedValue(
      channel({
        spaces: [
          {
            spaceID: 'sp_1',
            linkedAt: '2026-11-20T09:11:00Z',
            linkedByUserID: 'u',
          },
          {
            spaceID: 'sp_2',
            linkedAt: '2026-11-20T09:11:00Z',
            linkedByUserID: 'u',
          },
        ],
      }),
    );
    await page.linkHere();
    fixture.detectChanges();
    expect(api.linkSpace).toHaveBeenCalledWith(chID, 'sp_1');
    const rows = el.querySelectorAll('[data-test=space]');
    expect(rows[0].textContent).toContain('sp_1 (this Space)');
    expect(rows[1].textContent).toContain('Team');
    role = 'cancel';
    await page.unlink('sp_2');
    expect(api.unlinkSpace).not.toHaveBeenCalled();
    role = 'destructive';
    expect(el.querySelector('[data-test=link]')).toBeNull();
    api.unlinkSpace.mockRejectedValueOnce(httpError('forbidden', 403));
    await page.unlink('sp_2');
    fixture.detectChanges();
    expect(el.querySelector('[data-test=action-error]')?.textContent).toContain(
      'do not have access',
    );
  });

  it('shows a load error with retry, and loading first', async () => {
    setup();
    api.channel
      .mockRejectedValueOnce(httpError('channel_not_found', 404))
      .mockReturnValue(new Promise(() => undefined));
    const { fixture, page, el } = await render();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'could not find',
    );
    void page.load();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=loading]')).toBeTruthy();
  });

  it('deletes after confirmation and returns to channels', async () => {
    const navigateByUrl = setup();
    api.channel.mockResolvedValue(
      channel({
        destinations: [
          {
            id: 'd',
            platform: 'youtube',
            orientation: 'portrait',
            ingestURL: 'u',
            keyVersion: 1,
            updatedAt: '',
            updatedByUserID: 'u',
          },
        ],
      }),
    );
    const { page } = await render();
    role = 'cancel';
    await page.deleteChannel();
    expect(api.deleteChannel).not.toHaveBeenCalled();
    role = 'destructive';
    await page.deleteChannel();
    expect(api.deleteChannel).toHaveBeenCalledWith(chID);
    expect(navigateByUrl).toHaveBeenCalledWith('/space/family/sp_1/channels', {
      replaceUrl: true,
    });
    api.deleteChannel.mockRejectedValueOnce(httpError('unavailable', 503));
    await page.deleteChannel();
    expect(navigateByUrl).toHaveBeenCalledTimes(1);
  });
});
