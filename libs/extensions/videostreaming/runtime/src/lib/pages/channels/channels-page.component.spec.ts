import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { VideostreamingApiService } from '../../services/videostreaming-api.service';
import {
  FakeApi,
  chID,
  fakeApi,
  flush,
  httpError,
  routeWith,
} from '../../../testing/helpers';
import { ChannelsPageComponent } from './channels-page.component';

describe('ChannelsPageComponent', () => {
  let api: FakeApi;

  const render = async () => {
    const fixture = TestBed.createComponent(ChannelsPageComponent);
    fixture.detectChanges();
    await flush();
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  };

  beforeEach(() => {
    api = fakeApi();
    TestBed.configureTestingModule({
      imports: [ChannelsPageComponent],
      providers: [
        provideRouter([]),
        { provide: VideostreamingApiService, useValue: api },
        routeWith(),
      ],
    });
  });

  it('shows the empty state with an Add action', async () => {
    const el = await render();
    expect(el.querySelector('[data-test=empty]')).toBeTruthy();
    expect(el.querySelector('[data-test=add]')).toBeTruthy();
  });

  it('lists verified channels and pending claims', async () => {
    api.myChannels.mockResolvedValue([
      {
        platform: 'youtube',
        channelID: chID,
        title: 'Alex Live',
        status: 'verified',
      },
      {
        platform: 'youtube',
        channelID: 'UCzzzzzzzzzzzzzzzzzzzzzz',
        title: 'Brand',
        handle: '@brand',
        status: 'pending',
      },
    ]);
    const el = await render();
    expect(el.querySelector('[data-test=channel]')?.textContent).toContain(
      'Alex Live',
    );
    expect(el.querySelector('[data-test=pending]')?.textContent).toContain(
      'Not verified',
    );
  });

  it('shows an error with retry', async () => {
    api.myChannels.mockRejectedValueOnce(httpError('unavailable', 503));
    const fixture = TestBed.createComponent(ChannelsPageComponent);
    fixture.detectChanges();
    await flush();
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'Try again',
    );
    await fixture.componentInstance.load();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=empty]')).toBeTruthy();
  });

  it('shows loading first', () => {
    api.myChannels.mockReturnValue(new Promise(() => undefined));
    const fixture = TestBed.createComponent(ChannelsPageComponent);
    fixture.detectChanges();
    expect(
      (fixture.nativeElement as HTMLElement).querySelector(
        '[data-test=loading]',
      ),
    ).toBeTruthy();
  });
});
