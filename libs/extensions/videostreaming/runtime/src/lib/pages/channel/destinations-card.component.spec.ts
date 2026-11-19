import { TestBed } from '@angular/core/testing';
import { VideostreamingApiService } from '../../services/videostreaming-api.service';
import { IDestinationView } from '../../services/videostreaming.models';
import {
  FakeApi,
  chID,
  fakeAlerts,
  fakeApi,
  httpError,
} from '../../../testing/helpers';
import { DestinationsCardComponent } from './destinations-card.component';

const saved: IDestinationView = {
  id: 'd7Qa2m',
  platform: 'youtube',
  orientation: 'landscape',
  label: 'Main',
  ingestURL: 'rtmp://a.rtmp.youtube.com/live2',
  keyLast4: 'x7Qa',
  keyVersion: 1,
  updatedAt: '',
  updatedByUserID: 'u',
};

type Card = DestinationsCardComponent & {
  $draft: () =>
    | {
        key: string;
        orientation: string;
        destinationID?: string;
        label: string;
        ingestURL: string;
      }
    | undefined;
};

function draftOf(card: Card) {
  const d = card.$draft();
  if (!d) throw new Error('no draft');
  return d;
}

describe('DestinationsCardComponent', () => {
  let api: FakeApi;
  let role = 'destructive';

  const create = (destinations: IDestinationView[]) => {
    api = fakeApi();
    const alerts = fakeAlerts(() => role);
    TestBed.configureTestingModule({
      imports: [DestinationsCardComponent],
      providers: [
        { provide: VideostreamingApiService, useValue: api },
        alerts.provider,
      ],
    });
    const fixture = TestBed.createComponent(DestinationsCardComponent);
    fixture.componentRef.setInput('channelID', chID);
    fixture.componentRef.setInput('destinations', destinations);
    fixture.detectChanges();
    const changed: number[] = [];
    fixture.componentInstance.changed.subscribe(() => changed.push(1));
    return {
      fixture,
      card: fixture.componentInstance as Card,
      el: fixture.nativeElement as HTMLElement,
      changed,
      alerts,
    };
  };

  it('Empty: explains, Add opens a YouTube-prefilled landscape form; Save clears the key', async () => {
    const { fixture, card, el, changed } = create([]);
    expect(el.querySelector('[data-test=empty]')).toBeTruthy();
    card.add();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=form]')).toBeTruthy();
    const draft = draftOf(card);
    expect(draft.orientation).toBe('landscape');
    expect(draft.ingestURL).toBe('rtmp://a.rtmp.youtube.com/live2');
    draft.key = 'SECRET-KEY-1234';
    draft.label = ' Main ';
    api.saveDestination.mockResolvedValue(saved);
    await card.save();
    expect(api.saveDestination).toHaveBeenCalledWith({
      channelID: chID,
      destinationID: undefined,
      orientation: 'landscape',
      label: 'Main',
      ingestURL: 'rtmp://a.rtmp.youtube.com/live2',
      key: 'SECRET-KEY-1234',
    });
    expect(draft.key).toBe('');
    expect(card.$draft()).toBeUndefined();
    expect(changed).toHaveLength(1);
  });

  it('Saved: shows ••••last4; Add defaults to vertical when landscape exists', () => {
    const { fixture, card, el } = create([
      saved,
      {
        ...saved,
        id: 'dV3r9x',
        orientation: 'portrait',
        label: undefined,
        keyLast4: undefined,
        platform: 'custom',
      },
    ]);
    const rows = el.querySelectorAll('[data-test=saved]');
    expect(rows[0].textContent).toContain('YouTube ••••x7Qa');
    expect(rows[1].textContent).toContain('RTMP ••••');
    expect(rows[1].textContent).toContain('Vertical');
    card.add();
    fixture.detectChanges();
    expect(draftOf(card).orientation).toBe('portrait');
  });

  it('Replacing: inline form; a failed save keeps the text and says nothing changed', async () => {
    const { fixture, card, el } = create([saved]);
    card.replace(saved);
    fixture.detectChanges();
    expect(draftOf(card).destinationID).toBe(saved.id);
    expect(el.querySelector('[data-test=saved]')).toBeNull();
    draftOf(card).key = 'NEW';
    api.saveDestination.mockRejectedValue(httpError('bad_request', 400));
    await card.save();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'Nothing was changed',
    );
    expect(draftOf(card).key).toBe('NEW');
    card.cancel();
    fixture.detectChanges();
    expect(el.querySelector('[data-test=saved]')).toBeTruthy();
    await card.save(); // no draft
    expect(api.saveDestination).toHaveBeenCalledTimes(1);
  });

  it('Forget: confirms first', async () => {
    const { fixture, card, el, changed, alerts } = create([saved]);
    role = 'cancel';
    await card.forget(saved);
    expect(api.forgetDestination).not.toHaveBeenCalled();
    expect(alerts.create.mock.calls[0][0].message).toContain('ending x7Qa');
    role = 'destructive';
    await card.forget(saved);
    expect(api.forgetDestination).toHaveBeenCalledWith(chID, saved.id);
    expect(changed).toHaveLength(1);
    api.forgetDestination.mockRejectedValue(httpError('forbidden', 403));
    await card.forget({ ...saved, keyLast4: undefined, platform: 'custom' });
    fixture.detectChanges();
    expect(el.querySelector('[data-test=error]')?.textContent).toContain(
      'do not have access',
    );
  });
});
