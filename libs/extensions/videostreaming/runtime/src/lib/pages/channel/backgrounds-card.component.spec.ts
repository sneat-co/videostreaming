import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { BACKGROUND_UPLOADER } from '../../services/background-uploader';
import { VideostreamingApiService } from '../../services/videostreaming-api.service';
import { IBackgroundOption } from '../../services/videostreaming.models';
import {
  FakeApi,
  chID,
  fakeAlerts,
  fakeApi,
  httpError,
} from '../../../testing/helpers';
import { BackgroundsCardComponent } from './backgrounds-card.component';

const preset: IBackgroundOption = {
  id: 'sunrise-soft',
  title: 'Sunrise soft',
  landscapeURL: 'l',
  portraitURL: 'p',
  preset: true,
};
const coral: IBackgroundOption = {
  id: 'coral-calm',
  title: 'Coral calm',
  landscapeURL: 'l',
  portraitURL: 'p',
  preset: true,
};
const wall: IBackgroundOption = {
  thumbURL: 'https://media.sneat.co/m/m_1/thumbnail',
  id: 'bg_k2Pz00',
  title: 'Wall',
  landscapeURL: 'https://media.sneat.co/m/m_1/stream-landscape',
  portraitURL: 'x',
};

function fileEvent(file?: File): Event {
  const input = {
    files: file ? [file] : [],
    value: 'C:\\fake',
  } as unknown as HTMLInputElement;
  return { target: input } as unknown as Event;
}

describe('BackgroundsCardComponent', () => {
  let api: FakeApi;
  const upload = vi.fn();
  let role = 'destructive';

  const create = (
    over: {
      custom?: IBackgroundOption[];
      hasPortrait?: boolean;
      vertical?: boolean;
    } = {},
  ) => {
    api = fakeApi();
    upload.mockReset();
    TestBed.configureTestingModule({
      imports: [BackgroundsCardComponent],
      providers: [
        { provide: VideostreamingApiService, useValue: api },
        { provide: BACKGROUND_UPLOADER, useValue: { upload } },
        fakeAlerts(() => role).provider,
      ],
    });
    const fixture = TestBed.createComponent(BackgroundsCardComponent);
    const set = fixture.componentRef.setInput.bind(fixture.componentRef);
    set('channelID', chID);
    set('custom', over.custom ?? [wall]);
    set('presets', [preset, coral]);
    set('defaultChoice', { preset: 'sunrise-soft' });
    set('verticalByDefault', over.vertical ?? false);
    set('hasPortrait', over.hasPortrait ?? false);
    fixture.detectChanges();
    const changed: number[] = [];
    fixture.componentInstance.changed.subscribe(() => changed.push(1));
    return {
      fixture,
      card: fixture.componentInstance,
      el: fixture.nativeElement as HTMLElement,
      changed,
    };
  };

  it('lists uploads then presets, marks the default and explains the vertical toggle', () => {
    const { el } = create();
    const rows = el.querySelectorAll('[data-test=background]');
    expect(rows).toHaveLength(3);
    expect(rows[0].textContent).toContain('Your upload');
    expect(rows[0].querySelector('img')?.getAttribute('src')).toBe(
      'https://media.sneat.co/m/m_1/thumbnail',
    );
    expect(rows[1].querySelector('img')?.getAttribute('src')).toBe('l'); // no thumb: the landscape image
    expect(rows[1].querySelector('[data-test=default]')).toBeTruthy();
    expect(el.textContent).toContain('Add a vertical stream key');
    expect(el.querySelector('[data-test=upload]')).toBeTruthy();
  });

  it('hides Upload at 5 custom backgrounds', () => {
    const five = [1, 2, 3, 4, 5].map((i) => ({ ...wall, id: 'bg_' + i }));
    const { el } = create({ custom: five, hasPortrait: true });
    expect(el.querySelector('[data-test=upload]')).toBeNull();
  });

  it('sets the default background and vertical toggle', async () => {
    const { card, changed } = create({ hasPortrait: true });
    await card.setDefault(preset); // already default
    await card.setDefault(coral);
    await card.setDefault(wall);
    await card.setVertical(false); // unchanged
    await card.setVertical(true);
    expect(api.setDefaults.mock.calls).toEqual([
      [chID, { background: { preset: 'coral-calm' } }],
      [chID, { background: { backgroundID: 'bg_k2Pz00' } }],
      [chID, { verticalByDefault: true }],
    ]);
    expect(changed).toHaveLength(3);
    expect(card.isDefault(wall)).toBe(false);
  });

  it('uploads then adds the background', async () => {
    const { card, changed } = create();
    upload.mockImplementation(
      async (_f: File, progress: (p: number) => void) => {
        progress(40);
        return 'm_1';
      },
    );
    api.addBackground.mockResolvedValue(wall);
    await card.upload(
      fileEvent(new File(['x'], 'Studio wall.png', { type: 'image/png' })),
    );
    expect(api.addBackground).toHaveBeenCalledWith(chID, 'm_1', 'Studio wall');
    expect(changed).toHaveLength(1);
    await card.upload(fileEvent()); // nothing chosen
    expect(upload).toHaveBeenCalledTimes(1);
  });

  it('refuses a wrong file and shows upload and server errors', async () => {
    const { fixture, card, el } = create();
    await card.upload(
      fileEvent(new File(['x'], 'a.webp', { type: 'image/webp' })),
    );
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'JPEG or PNG',
    );
    expect(upload).not.toHaveBeenCalled();
    upload.mockRejectedValueOnce(new Error('The upload failed. Try again.'));
    await card.upload(
      fileEvent(new File(['x'], 'a.png', { type: 'image/png' })),
    );
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'upload failed',
    );
    upload.mockResolvedValue('m_1');
    api.addBackground.mockRejectedValueOnce(
      httpError('background_invalid', 422),
    );
    await card.upload(
      fileEvent(new File(['x'], 'a.png', { type: 'image/png' })),
    );
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      '1920x1080',
    );
    api.setDefaults.mockRejectedValueOnce(httpError('unavailable', 503));
    await card.setDefault(coral);
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'Try again',
    );
  });

  it('deletes after confirmation', async () => {
    const { card } = create();
    const stop = vi.fn();
    role = 'cancel';
    await card.remove(wall, { stopPropagation: stop } as unknown as Event);
    expect(api.deleteBackground).not.toHaveBeenCalled();
    role = 'destructive';
    await card.remove(wall, { stopPropagation: stop } as unknown as Event);
    expect(api.deleteBackground).toHaveBeenCalledWith(chID, wall.id);
    expect(stop).toHaveBeenCalledTimes(2);
  });
});
