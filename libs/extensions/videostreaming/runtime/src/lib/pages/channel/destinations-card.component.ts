import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { FormsModule } from '@angular/forms';
import {
  AlertController,
  IonBadge,
  IonButton,
  IonButtons,
  IonCard,
  IonIcon,
  IonInput,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonList,
  IonNote,
  IonSelect,
  IonSelectOption,
  IonSpinner,
} from '@ionic/angular';
import {
  IDestinationView,
  Orientation,
  YOUTUBE_INGEST_URL,
} from '../../services/videostreaming.models';
import {
  VideostreamingApiService,
  errorMessage,
} from '../../services/videostreaming-api.service';

interface IDraft {
  destinationID?: string; // set when replacing
  orientation: Orientation;
  label: string;
  ingestURL: string;
  key: string;
}

// The saved stream keys of a channel (write-only: the browser never receives
// a key back). States per the approved proposal 1.9: Empty (add form),
// Saved (row ••••last4 with Replace / Forget), Replacing (inline key field,
// old key stays in use until Save succeeds), Forget (confirmation), save error
// (form keeps its text). The key is cleared from component state right after
// a successful save.
@Component({
  selector: 'videostreaming-destinations-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    NgTemplateOutlet,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonButtons,
    IonButton,
    IonIcon,
    IonList,
    IonItem,
    IonInput,
    IonSelect,
    IonSelectOption,
    IonNote,
    IonBadge,
    IonSpinner,
  ],
  template: `
    <ion-card>
      <ion-item-divider color="light">
        <ion-label>Stream keys</ion-label>
        @if (!$draft() && destinations().length < 6) {
          <ion-buttons slot="end">
            <ion-button color="medium" (click)="add()" data-test="add"
              ><ion-icon name="add" slot="start" />Add</ion-button
            >
          </ion-buttons>
        }
      </ion-item-divider>
      <ion-list>
        @for (d of destinations(); track d.id) {
          @if ($draft()?.destinationID === d.id) {
            <ng-container *ngTemplateOutlet="form" />
          } @else {
            <ion-item data-test="saved">
              <ion-icon
                [name]="
                  d.orientation === 'portrait'
                    ? 'phone-portrait-outline'
                    : 'tv-outline'
                "
                slot="start"
                color="medium"
              />
              <ion-label>
                {{ d.platform === 'youtube' ? 'YouTube' : 'RTMP' }}
                {{ d.keyLast4 ? '••••' + d.keyLast4 : '••••' }}
                <ion-icon name="checkmark-circle" color="success" />
                <p>
                  {{
                    d.label ||
                      (d.orientation === 'portrait' ? 'Vertical' : 'Landscape')
                  }}
                </p>
              </ion-label>
              @if (d.orientation === 'portrait') {
                <ion-badge slot="end" color="medium">9:16</ion-badge>
              }
              <ion-button
                slot="end"
                fill="clear"
                color="medium"
                (click)="replace(d)"
                [disabled]="!!$draft()"
                data-test="replace"
                >Replace</ion-button
              >
              <ion-button
                slot="end"
                fill="clear"
                color="danger"
                (click)="forget(d)"
                [disabled]="!!$draft()"
                data-test="forget"
                >Forget</ion-button
              >
            </ion-item>
          }
        } @empty {
          @if (!$draft()) {
            <ion-item lines="none" data-test="empty">
              <ion-label class="ion-text-wrap"
                >No saved key yet. Paste your YouTube stream key once; we keep
                it encrypted and never show it again.</ion-label
              >
            </ion-item>
          }
        }
        @if (!$draft() && $error(); as error) {
          <ion-item lines="none"
            ><ion-note color="danger" data-test="error">{{
              error
            }}</ion-note></ion-item
          >
        }
        @if ($draft() && !$draft()?.destinationID) {
          <ng-container *ngTemplateOutlet="form" />
        }
      </ion-list>
    </ion-card>

    <ng-template #form>
      @if ($draft(); as draft) {
        <ion-item data-test="form">
          <ion-select
            label="Orientation"
            [(ngModel)]="draft.orientation"
            interface="popover"
          >
            <ion-select-option value="landscape"
              >Landscape 16:9</ion-select-option
            >
            <ion-select-option value="portrait"
              >Vertical 9:16 (second YouTube key)</ion-select-option
            >
          </ion-select>
        </ion-item>
        <ion-item>
          <ion-input
            label="Label"
            labelPlacement="stacked"
            [(ngModel)]="draft.label"
            maxlength="40"
            placeholder="Main channel"
          />
        </ion-item>
        <ion-item>
          <ion-input
            label="RTMP ingest URL"
            labelPlacement="stacked"
            [(ngModel)]="draft.ingestURL"
          />
        </ion-item>
        <ion-item>
          <ion-input
            label="Stream key"
            labelPlacement="stacked"
            type="password"
            autocomplete="off"
            [(ngModel)]="draft.key"
            data-test="key"
          />
        </ion-item>
        <ion-item lines="none">
          <ion-note>Saved encrypted. We never show it again.</ion-note>
        </ion-item>
        @if ($error(); as error) {
          <ion-item lines="none"
            ><ion-note color="danger" data-test="error">{{
              error
            }}</ion-note></ion-item
          >
        }
        <ion-item lines="none">
          <ion-button
            (click)="save()"
            [disabled]="$busy() || !draft.key || !draft.ingestURL"
            data-test="save"
          >
            @if ($busy()) {
              <ion-spinner name="dots" />
            } @else {
              Save
            }
          </ion-button>
          <ion-button
            fill="clear"
            color="medium"
            (click)="cancel()"
            [disabled]="$busy()"
            >Cancel</ion-button
          >
        </ion-item>
      }
    </ng-template>
  `,
})
export class DestinationsCardComponent {
  private readonly api = inject(VideostreamingApiService);
  private readonly alerts = inject(AlertController);

  readonly channelID = input.required<string>();
  readonly destinations = input.required<readonly IDestinationView[]>();
  readonly changed = output<void>();

  protected readonly $draft = signal<IDraft | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);

  add(): void {
    const hasLandscape = this.destinations().some(
      (d) => d.orientation === 'landscape',
    );
    this.$error.set(undefined);
    this.$draft.set({
      orientation: hasLandscape ? 'portrait' : 'landscape',
      label: '',
      ingestURL: YOUTUBE_INGEST_URL,
      key: '',
    });
  }

  replace(d: IDestinationView): void {
    this.$error.set(undefined);
    this.$draft.set({
      destinationID: d.id,
      orientation: d.orientation,
      label: d.label ?? '',
      ingestURL: d.ingestURL,
      key: '',
    });
  }

  cancel(): void {
    this.$draft.set(undefined);
    this.$error.set(undefined);
  }

  async save(): Promise<void> {
    const draft = this.$draft();
    if (!draft || this.$busy()) return;
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      await this.api.saveDestination({
        channelID: this.channelID(),
        destinationID: draft.destinationID,
        orientation: draft.orientation,
        label: draft.label.trim() || undefined,
        ingestURL: draft.ingestURL.trim(),
        key: draft.key,
      });
      draft.key = '';
      this.$draft.set(undefined);
      this.changed.emit();
    } catch (err) {
      this.$error.set(
        `We could not save the key. Nothing was changed. ${errorMessage(err)}`,
      );
    } finally {
      this.$busy.set(false);
    }
  }

  async forget(d: IDestinationView): Promise<void> {
    const alert = await this.alerts.create({
      header: 'Forget this key?',
      message: `Forget the ${d.platform === 'youtube' ? 'YouTube' : 'RTMP'} key ending ${d.keyLast4 || '••••'}? You will need to paste it again to stream.`,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Forget', role: 'destructive' },
      ],
    });
    await alert.present();
    const { role } = await alert.onDidDismiss();
    if (role !== 'destructive') return;
    try {
      await this.api.forgetDestination(this.channelID(), d.id);
      this.changed.emit();
    } catch (err) {
      this.$error.set(errorMessage(err));
    }
  }
}
