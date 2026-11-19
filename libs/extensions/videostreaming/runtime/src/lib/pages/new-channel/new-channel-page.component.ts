import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  inject,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import { ActivatedRoute, Router } from '@angular/router';
import {
  IonBackButton,
  IonButton,
  IonButtons,
  IonCard,
  IonCardContent,
  IonContent,
  IonHeader,
  IonIcon,
  IonInput,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonList,
  IonNote,
  IonSpinner,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { IClaimView } from '../../services/videostreaming.models';
import {
  VideostreamingApiService,
  errorMessage,
} from '../../services/videostreaming-api.service';
import { spacePageUrl } from '../space-url';

// Flow: channels --Add--> new-channel (1. channel address -> Get code,
// 2. paste the code into the YouTube description -> Verify) --verified-->
// channel/:channelID (replaceUrl, so Back does not reopen this form).
// Cancel / Back -> channels. Entry with ?channel=UC… resumes a pending claim.
@Component({
  selector: 'videostreaming-new-channel-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
    IonCard,
    IonCardContent,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
    IonInput,
    IonButton,
    IonIcon,
    IonNote,
    IonSpinner,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"
          ><ion-back-button [defaultHref]="backHref"
        /></ion-buttons>
        <ion-title>Add a YouTube channel</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      @if ($claim(); as claim) {
        <ion-card data-test="code-step">
          <ion-item-divider color="light">
            <ion-label>Prove it is your channel: {{ claim.title }}</ion-label>
          </ion-item-divider>
          <ion-card-content>
            <p>
              1. In YouTube Studio, open <b>Customization → Basic info</b> and
              add this code anywhere in the channel description:
            </p>
            <ion-item lines="none">
              <ion-label class="ion-text-center"
                ><h1 data-test="code">{{ claim.code }}</h1></ion-label
              >
              <ion-button
                slot="end"
                fill="clear"
                color="medium"
                (click)="copy(claim.code)"
                aria-label="Copy code"
              >
                <ion-icon name="copy-outline" />
              </ion-button>
            </ion-item>
            <p>
              2. Publish the description, then press Verify. The code works for
              15 minutes; you can remove it after. On a channel someone already
              connected, this proof makes you a co-owner.
            </p>
            @if ($error(); as error) {
              <ion-note color="danger" data-test="error">{{ error }}</ion-note>
            }
            <div class="ion-padding-top">
              <ion-button
                (click)="verify()"
                [disabled]="$busy()"
                data-test="verify"
              >
                @if ($busy()) {
                  <ion-spinner name="dots" />
                } @else {
                  Verify
                }
              </ion-button>
              <ion-button
                fill="clear"
                color="medium"
                (click)="restart()"
                [disabled]="$busy()"
                >Use another channel</ion-button
              >
            </div>
          </ion-card-content>
        </ion-card>
      } @else {
        <ion-card data-test="address-step">
          <ion-item-divider color="light"
            ><ion-label>Your YouTube channel</ion-label></ion-item-divider
          >
          <ion-list>
            <ion-item>
              <ion-input
                label="Channel address or @handle"
                labelPlacement="stacked"
                placeholder="https://www.youtube.com/@yourchannel"
                [(ngModel)]="channel"
                (keyup.enter)="getCode()"
                [disabled]="$busy()"
                data-test="channel-input"
              />
            </ion-item>
          </ion-list>
          <ion-card-content>
            @if ($error(); as error) {
              <ion-note color="danger" data-test="error">{{ error }}</ion-note>
            }
            <ion-button
              (click)="getCode()"
              [disabled]="$busy() || !channel.trim()"
              data-test="get-code"
            >
              @if ($busy()) {
                <ion-spinner name="dots" />
              } @else {
                Get code
              }
            </ion-button>
            <ion-button fill="clear" color="medium" (click)="cancel()"
              >Cancel</ion-button
            >
          </ion-card-content>
        </ion-card>
      }
    </ion-content>
  `,
})
export class NewChannelPageComponent implements OnInit {
  private readonly api = inject(VideostreamingApiService);
  private readonly router = inject(Router);
  private readonly route = inject(ActivatedRoute);

  protected channel = '';
  protected readonly $claim = signal<IClaimView | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly backHref = spacePageUrl(this.route, 'channels');

  ngOnInit(): void {
    const resume = this.route.snapshot.queryParamMap.get('channel');
    if (resume) {
      this.channel = resume;
      void this.getCode();
    }
  }

  async getCode(): Promise<void> {
    if (!this.channel.trim() || this.$busy()) return;
    await this.run(async () =>
      this.$claim.set(await this.api.claim(this.channel.trim())),
    );
  }

  async verify(): Promise<void> {
    const claim = this.$claim();
    if (!claim || this.$busy()) return;
    await this.run(async () => {
      const ch = await this.api.verify(claim.channelID);
      await this.router.navigate(['..', 'channel', ch.channelID], {
        relativeTo: this.route,
        replaceUrl: true,
      });
    });
  }

  restart(): void {
    this.$claim.set(undefined);
    this.$error.set(undefined);
  }

  cancel(): void {
    void this.router.navigateByUrl(this.backHref);
  }

  copy(code: string): void {
    void navigator.clipboard?.writeText(code);
  }

  private async run(work: () => Promise<void>): Promise<void> {
    this.$busy.set(true);
    this.$error.set(undefined);
    try {
      await work();
    } catch (err) {
      this.$error.set(errorMessage(err));
    } finally {
      this.$busy.set(false);
    }
  }
}
