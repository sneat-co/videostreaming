import { HttpErrorResponse } from '@angular/common/http';
import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import {
  AlertController,
  IonButton,
  IonButtons,
  IonCard,
  IonIcon,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonList,
  IonNote,
  IonProgressBar,
  IonThumbnail,
  IonToggle,
} from '@ionic/angular';
import {
  BACKGROUND_UPLOADER,
  checkBackgroundFile,
} from '../../services/background-uploader';
import {
  IBackgroundChoice,
  IBackgroundOption,
} from '../../services/videostreaming.models';
import {
  VideostreamingApiService,
  errorMessage,
} from '../../services/videostreaming-api.service';

// Backgrounds of a channel: the 8 built-in presets and up to 5 custom
// uploads (JPEG/PNG, <= 8 MB, >= 1920x1080 or 1080x1920). One of them is the
// default for new shows; "Vertical by default" needs a vertical stream key.
@Component({
  selector: 'videostreaming-backgrounds-card',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    IonCard,
    IonItemDivider,
    IonLabel,
    IonButtons,
    IonButton,
    IonIcon,
    IonList,
    IonItem,
    IonThumbnail,
    IonNote,
    IonToggle,
    IonProgressBar,
  ],
  styles: [
    `
      ion-thumbnail {
        --size: 64px;
        width: 112px;
      }
      ion-thumbnail img {
        object-fit: cover;
      }
    `,
  ],
  template: `
    <ion-card>
      <ion-item-divider color="light">
        <ion-label>Backgrounds</ion-label>
        @if (custom().length < 5) {
          <ion-buttons slot="end">
            <ion-button
              color="medium"
              (click)="file.click()"
              [disabled]="$progress() !== undefined"
              data-test="upload"
            >
              <ion-icon name="cloud-upload-outline" slot="start" />Upload
            </ion-button>
          </ion-buttons>
        }
      </ion-item-divider>
      <input
        #file
        type="file"
        accept="image/jpeg,image/png"
        hidden
        (change)="upload($event)"
        data-test="file"
      />
      <ion-list>
        <ion-item>
          <ion-toggle
            [checked]="verticalByDefault()"
            [disabled]="!hasPortrait() || $busy()"
            (ionChange)="setVertical($event.detail.checked)"
            data-test="vertical"
          >
            Also stream vertical (9:16) by default
          </ion-toggle>
        </ion-item>
        @if (!hasPortrait()) {
          <ion-item lines="none"
            ><ion-note
              >Add a vertical stream key to turn this on.</ion-note
            ></ion-item
          >
        }
        @if ($progress(); as p) {
          <ion-item lines="none"
            ><ion-progress-bar [value]="p / 100" data-test="progress"
          /></ion-item>
        }
        @if ($error(); as error) {
          <ion-item lines="none"
            ><ion-note color="danger" data-test="error">{{
              error
            }}</ion-note></ion-item
          >
        }
        @for (bg of $all(); track bg.id) {
          <ion-item
            [button]="!isDefault(bg)"
            (click)="setDefault(bg)"
            [detail]="false"
            data-test="background"
          >
            <ion-thumbnail slot="start"
              ><img [src]="bg.thumbURL || bg.landscapeURL" [alt]="bg.title"
            /></ion-thumbnail>
            <ion-label>
              {{ bg.title }}
              <p>{{ bg.preset ? 'Built-in' : 'Your upload' }}</p>
            </ion-label>
            @if (isDefault(bg)) {
              <ion-icon
                slot="end"
                name="checkmark-circle"
                color="success"
                aria-label="Default"
                data-test="default"
              />
            }
            @if (!bg.preset) {
              <ion-button
                slot="end"
                fill="clear"
                color="danger"
                (click)="remove(bg, $event)"
                aria-label="Delete"
                data-test="delete"
              >
                <ion-icon name="trash-outline" />
              </ion-button>
            }
          </ion-item>
        }
      </ion-list>
    </ion-card>
  `,
})
export class BackgroundsCardComponent {
  private readonly api = inject(VideostreamingApiService);
  private readonly uploader = inject(BACKGROUND_UPLOADER);
  private readonly alerts = inject(AlertController);

  readonly channelID = input.required<string>();
  readonly custom = input.required<readonly IBackgroundOption[]>();
  readonly presets = input.required<readonly IBackgroundOption[]>();
  readonly defaultChoice = input.required<IBackgroundChoice>();
  readonly verticalByDefault = input.required<boolean>();
  readonly hasPortrait = input.required<boolean>();
  readonly changed = output<void>();

  protected readonly $all = computed(() => [
    ...this.custom(),
    ...this.presets(),
  ]);
  protected readonly $busy = signal(false);
  protected readonly $progress = signal<number | undefined>(undefined);
  protected readonly $error = signal<string | undefined>(undefined);

  isDefault(bg: IBackgroundOption): boolean {
    const d = this.defaultChoice();
    return bg.preset ? d.preset === bg.id : d.backgroundID === bg.id;
  }

  async setDefault(bg: IBackgroundOption): Promise<void> {
    if (this.isDefault(bg)) return;
    await this.run(() =>
      this.api.setDefaults(this.channelID(), {
        background: bg.preset ? { preset: bg.id } : { backgroundID: bg.id },
      }),
    );
  }

  async setVertical(on: boolean): Promise<void> {
    if (on === this.verticalByDefault()) return;
    await this.run(() =>
      this.api.setDefaults(this.channelID(), { verticalByDefault: on }),
    );
  }

  async upload(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    const problem = checkBackgroundFile(file);
    if (problem) {
      this.$error.set(problem);
      return;
    }
    this.$error.set(undefined);
    this.$progress.set(0);
    try {
      const mediaID = await this.uploader.upload(file, (p) =>
        this.$progress.set(p),
      );
      await this.api.addBackground(
        this.channelID(),
        mediaID,
        file.name.replace(/\.[^.]+$/, '').slice(0, 40),
      );
      this.changed.emit();
    } catch (err) {
      this.$error.set(
        err instanceof HttpErrorResponse || !(err instanceof Error)
          ? errorMessage(err)
          : err.message,
      );
    } finally {
      this.$progress.set(undefined);
    }
  }

  async remove(bg: IBackgroundOption, event: Event): Promise<void> {
    event.stopPropagation();
    const alert = await this.alerts.create({
      header: 'Delete this background?',
      message: `Shows that use “${bg.title}” switch to the default preset.`,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Delete', role: 'destructive' },
      ],
    });
    await alert.present();
    if ((await alert.onDidDismiss()).role !== 'destructive') return;
    await this.run(() => this.api.deleteBackground(this.channelID(), bg.id));
  }

  private async run(work: () => Promise<void>): Promise<void> {
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      await work();
      this.changed.emit();
    } catch (err) {
      this.$error.set(errorMessage(err));
    } finally {
      this.$busy.set(false);
    }
  }
}
