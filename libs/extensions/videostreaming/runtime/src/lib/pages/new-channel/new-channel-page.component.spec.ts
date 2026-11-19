import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { vi } from 'vitest';
import { VideostreamingApiService } from '../../services/videostreaming-api.service';
import {
  FakeApi,
  channel,
  chID,
  fakeApi,
  flush,
  httpError,
  routeWith,
} from '../../../testing/helpers';
import { NewChannelPageComponent } from './new-channel-page.component';

type Page = NewChannelPageComponent & { channel: string };

describe('NewChannelPageComponent', () => {
  let api: FakeApi;
  const claim = {
    platform: 'youtube',
    channelID: chID,
    title: 'Alex Live',
    code: 'askstage-7Q2M9K',
    expiresAt: '',
  };

  const setup = (query: Record<string, string> = {}) => {
    api = fakeApi();
    TestBed.configureTestingModule({
      imports: [NewChannelPageComponent],
      providers: [
        provideRouter([]),
        { provide: VideostreamingApiService, useValue: api },
        routeWith({}, query),
      ],
    });
    const router = TestBed.inject(Router);
    const navigate = vi.spyOn(router, 'navigate').mockResolvedValue(true);
    const navigateByUrl = vi
      .spyOn(router, 'navigateByUrl')
      .mockResolvedValue(true);
    return { navigate, navigateByUrl };
  };

  const create = () => {
    const fixture = TestBed.createComponent(NewChannelPageComponent);
    fixture.detectChanges();
    return {
      fixture,
      page: fixture.componentInstance as Page,
      el: fixture.nativeElement as HTMLElement,
    };
  };

  it('gets a code, verifies and redirects to the channel with replaceUrl', async () => {
    const { navigate } = setup();
    api.claim.mockResolvedValue(claim);
    api.verify.mockResolvedValue(channel());
    const { fixture, page, el } = create();
    expect(el.querySelector('[data-test=address-step]')).toBeTruthy();
    await page.getCode(); // empty: ignored
    expect(api.claim).not.toHaveBeenCalled();
    page.channel = ' @alexlive ';
    await page.getCode();
    fixture.detectChanges();
    expect(api.claim).toHaveBeenCalledWith('@alexlive');
    expect(el.querySelector('[data-test=code]')?.textContent).toContain(
      'askstage-7Q2M9K',
    );
    await page.verify();
    expect(navigate).toHaveBeenCalledWith(
      ['..', 'channel', chID],
      expect.objectContaining({ replaceUrl: true }),
    );
  });

  it('keeps the code and shows the reason when verification fails', async () => {
    setup();
    api.claim.mockResolvedValue(claim);
    api.verify.mockRejectedValue(httpError('code_not_in_description'));
    const { fixture, page, el } = create();
    page.channel = chID;
    await page.getCode();
    await page.verify();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'did not find the code',
    );
    expect(el.querySelector('[data-test=code-step]')).toBeTruthy();
    page.restart();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=address-step]')).toBeTruthy();
    await page.verify(); // no claim: nothing
    expect(api.verify).toHaveBeenCalledTimes(1);
  });

  it('shows a claim error and cancels back to channels', async () => {
    const { navigateByUrl } = setup();
    api.claim.mockRejectedValue(httpError('channel_already_verified'));
    const { fixture, page, el } = create();
    page.channel = chID;
    await page.getCode();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'already connected',
    );
    page.cancel();
    expect(navigateByUrl).toHaveBeenCalledWith('/space/family/sp_1/channels');
  });

  it('resumes a pending claim from ?channel= and copies the code', async () => {
    setup({ channel: chID });
    api.claim.mockResolvedValue(claim);
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    const { page } = create();
    await flush();
    expect(api.claim).toHaveBeenCalledWith(chID);
    page.copy('askstage-7Q2M9K');
    expect(writeText).toHaveBeenCalledWith('askstage-7Q2M9K');
  });
});
