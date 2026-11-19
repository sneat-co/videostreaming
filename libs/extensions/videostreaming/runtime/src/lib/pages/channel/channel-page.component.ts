import { DatePipe } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { ActivatedRoute, Router } from '@angular/router';
import { SneatUserService } from '@sneat/auth-core';
import {
  AlertController,
  IonBackButton,
  IonBadge,
  IonButton,
  IonButtons,
  IonCard,
  IonContent,
  IonHeader,
  IonIcon,
  IonItem,
  IonItemDivider,
  IonLabel,
  IonList,
  IonNote,
  IonSkeletonText,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { IChannelView } from '../../services/videostreaming.models';
import {
  VideostreamingApiService,
  errorMessage,
} from '../../services/videostreaming-api.service';
import { routeParam } from '../route-params';
import { spacePageUrl } from '../space-url';
import { BackgroundsCardComponent } from './backgrounds-card.component';
import { DestinationsCardComponent } from './destinations-card.component';

// Channel settings. Entry: channels list, or new-channel after verification
// (replaceUrl). Loads from :channelID on a cold deep link. Exits: Back ->
// channels; Delete -> channels (replaceUrl). Linking uses the current Space
// from the URL.
@Component({
  selector: 'videostreaming-channel-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    DatePipe,
    DestinationsCardComponent,
    BackgroundsCardComponent,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonList,
    IonItem,
    IonButton,
    IonIcon,
    IonNote,
    IonBadge,
    IonSkeletonText,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"
          ><ion-back-button [defaultHref]="backHref"
        /></ion-buttons>
        <ion-title>{{ $channel()?.title || 'Channel' }}</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      @if ($error(); as error) {
        <ion-card>
          <ion-item-divider color="light"
            ><ion-label>Could not load the channel</ion-label></ion-item-divider
          >
          <ion-item lines="none" data-test="error">
            <ion-label class="ion-text-wrap">{{ error }}</ion-label>
            <ion-button slot="end" fill="clear" (click)="load()"
              >Retry</ion-button
            >
          </ion-item>
        </ion-card>
      } @else if ($channel(); as ch) {
        <ion-card>
          <ion-item-divider color="light">
            <ion-label>YouTube channel</ion-label>
            <ion-buttons slot="end">
              <ion-button
                color="medium"
                (click)="deleteChannel()"
                aria-label="Delete channel"
                data-test="delete-channel"
              >
                <ion-icon name="trash-outline" />
              </ion-button>
            </ion-buttons>
          </ion-item-divider>
          <ion-item lines="none">
            <ion-icon name="logo-youtube" color="danger" slot="start" />
            <ion-label>
              {{ ch.title }}
              <p>{{ ch.handle || ch.channelID }}</p>
            </ion-label>
            <ion-badge slot="end" color="success">Verified</ion-badge>
          </ion-item>
        </ion-card>

        <videostreaming-destinations-card
          [channelID]="ch.channelID"
          [destinations]="ch.destinations"
          (changed)="load(true)"
        />

        <videostreaming-backgrounds-card
          [channelID]="ch.channelID"
          [custom]="ch.backgrounds"
          [presets]="ch.presets"
          [defaultChoice]="ch.default"
          [verticalByDefault]="ch.verticalByDefault"
          [hasPortrait]="$hasPortrait()"
          (changed)="load(true)"
        />

        <ion-card>
          <ion-item-divider color="light">
            <ion-label>Spaces that can go live on this channel</ion-label>
            @if (!$linkedHere() && spaceID) {
              <ion-buttons slot="end">
                <ion-button
                  color="medium"
                  (click)="linkHere()"
                  [disabled]="$busy()"
                  data-test="link"
                >
                  <ion-icon name="add" slot="start" />Use in this Space
                </ion-button>
              </ion-buttons>
            }
          </ion-item-divider>
          <ion-list>
            @for (s of ch.spaces; track s.spaceID) {
              <ion-item data-test="space">
                <ion-label>
                  {{ spaceTitle(s.spaceID) }}
                  <p>Linked {{ s.linkedAt | date: 'mediumDate' }}</p>
                </ion-label>
                <ion-button
                  slot="end"
                  fill="clear"
                  color="medium"
                  (click)="unlink(s.spaceID)"
                  [disabled]="$busy()"
                  data-test="unlink"
                  >Unlink</ion-button
                >
              </ion-item>
            } @empty {
              <ion-item lines="none" data-test="no-spaces">
                <ion-label class="ion-text-wrap"
                  >No Space uses this channel yet. Link this Space to pick the
                  channel when you go live.</ion-label
                >
              </ion-item>
            }
            @if ($actionError(); as error) {
              <ion-item lines="none"
                ><ion-note color="danger" data-test="action-error">{{
                  error
                }}</ion-note></ion-item
              >
            }
          </ion-list>
        </ion-card>
      } @else {
        <ion-card data-test="loading">
          <ion-item-divider color="light"
            ><ion-label>Channel</ion-label></ion-item-divider
          >
          <ion-item lines="none"
            ><ion-skeleton-text animated style="width: 70%"
          /></ion-item>
        </ion-card>
      }
    </ion-content>
  `,
})
export class ChannelPageComponent implements OnInit {
  private readonly api = inject(VideostreamingApiService);
  private readonly route = inject(ActivatedRoute);
  private readonly router = inject(Router);
  private readonly alerts = inject(AlertController);
  private readonly userService = inject(SneatUserService, { optional: true });
  protected readonly $spaceTitles = signal<Record<string, string>>({});

  constructor() {
    this.userService?.userState
      .pipe(takeUntilDestroyed())
      .subscribe((state) => {
        const titles: Record<string, string> = {};
        for (const [id, brief] of Object.entries(state?.record?.spaces ?? {})) {
          if (brief?.title) titles[id] = brief.title;
        }
        this.$spaceTitles.set(titles);
      });
  }

  protected readonly channelID = routeParam(this.route, 'channelID') ?? '';
  protected readonly spaceID = routeParam(this.route, 'spaceID');
  protected readonly backHref = spacePageUrl(this.route, 'channels');

  protected readonly $channel = signal<IChannelView | undefined>(undefined);
  protected readonly $error = signal<string | undefined>(undefined);
  protected readonly $actionError = signal<string | undefined>(undefined);
  protected readonly $busy = signal(false);
  protected readonly $hasPortrait = computed(() =>
    (this.$channel()?.destinations ?? []).some(
      (d) => d.orientation === 'portrait',
    ),
  );
  protected readonly $linkedHere = computed(() =>
    (this.$channel()?.spaces ?? []).some((s) => s.spaceID === this.spaceID),
  );

  ngOnInit(): void {
    void this.load();
  }

  /** Loads the channel; a refresh keeps the current view while it runs. */
  async load(refresh = false): Promise<void> {
    this.$error.set(undefined);
    if (!refresh) this.$channel.set(undefined);
    try {
      this.$channel.set(await this.api.channel(this.channelID));
    } catch (err) {
      this.$error.set(errorMessage(err));
    }
  }

  async linkHere(): Promise<void> {
    if (!this.spaceID) return;
    const spaceID = this.spaceID;
    await this.act(() => this.api.linkSpace(this.channelID, spaceID));
  }

  /** A linked Space's title from the signed-in user's Space briefs (no
   * extra read); Spaces the user is not a member of show their ID. */
  spaceTitle(spaceID: string): string {
    const title = this.$spaceTitles()[spaceID];
    const name = title || spaceID;
    return spaceID === this.spaceID ? `${name} (this Space)` : name;
  }

  async unlink(spaceID: string): Promise<void> {
    const alert = await this.alerts.create({
      header: 'Unlink this Space?',
      message: `Shows in ${this.spaceTitle(spaceID)} can no longer go live on this channel until it is linked again.`,
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Unlink', role: 'destructive' },
      ],
    });
    await alert.present();
    if ((await alert.onDidDismiss()).role !== 'destructive') return;
    await this.act(() => this.api.unlinkSpace(this.channelID, spaceID));
  }

  async deleteChannel(): Promise<void> {
    const alert = await this.alerts.create({
      header: 'Delete this channel?',
      message:
        'Its saved stream keys and backgrounds are deleted, and no Space can go live on it until you add it again.',
      buttons: [
        { text: 'Cancel', role: 'cancel' },
        { text: 'Delete', role: 'destructive' },
      ],
    });
    await alert.present();
    if ((await alert.onDidDismiss()).role !== 'destructive') return;
    try {
      await this.api.deleteChannel(this.channelID);
      await this.router.navigateByUrl(this.backHref, { replaceUrl: true });
    } catch (err) {
      this.$actionError.set(errorMessage(err));
    }
  }

  private async act(work: () => Promise<void>): Promise<void> {
    this.$busy.set(true);
    this.$actionError.set(undefined);
    try {
      await work();
      await this.load(true);
    } catch (err) {
      this.$actionError.set(errorMessage(err));
    } finally {
      this.$busy.set(false);
    }
  }
}
