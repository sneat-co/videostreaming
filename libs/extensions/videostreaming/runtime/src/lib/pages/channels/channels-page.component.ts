import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  inject,
  signal,
} from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import {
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
  IonSkeletonText,
  IonTitle,
  IonToolbar,
} from '@ionic/angular';
import { IChannelSummary } from '../../services/videostreaming.models';
import {
  VideostreamingApiService,
  errorMessage,
} from '../../services/videostreaming-api.service';
import { spacePageUrl } from '../space-url';

// Entry: the space menu "Streaming channels". Exits: "Add" -> new-channel;
// a verified row -> channel/:channelID; a pending row -> new-channel?channel=ID
// (shows its code again so the owner can verify).
@Component({
  selector: 'videostreaming-channels-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RouterLink,
    IonHeader,
    IonToolbar,
    IonButtons,
    IonBackButton,
    IonTitle,
    IonContent,
    IonCard,
    IonItemDivider,
    IonLabel,
    IonButton,
    IonIcon,
    IonList,
    IonItem,
    IonBadge,
    IonSkeletonText,
  ],
  template: `
    <ion-header>
      <ion-toolbar color="light">
        <ion-buttons slot="start"
          ><ion-back-button [defaultHref]="backHref"
        /></ion-buttons>
        <ion-title>Streaming channels</ion-title>
      </ion-toolbar>
    </ion-header>
    <ion-content>
      <ion-card>
        <ion-item-divider color="light">
          <ion-label>YouTube channels</ion-label>
          <ion-buttons slot="end">
            <ion-button
              color="medium"
              routerLink="../new-channel"
              data-test="add"
            >
              <ion-icon name="add" slot="start" />Add
            </ion-button>
          </ion-buttons>
        </ion-item-divider>
        <ion-list>
          @if ($error(); as error) {
            <ion-item lines="none" data-test="error">
              <ion-label color="danger">{{ error }}</ion-label>
              <ion-button slot="end" fill="clear" (click)="load()"
                >Retry</ion-button
              >
            </ion-item>
          } @else if ($channels(); as channels) {
            @for (ch of channels; track ch.channelID) {
              @if (ch.status === 'verified') {
                <ion-item
                  [routerLink]="['../channel', ch.channelID]"
                  detail
                  data-test="channel"
                >
                  <ion-icon name="logo-youtube" slot="start" color="danger" />
                  <ion-label
                    >{{ ch.title }}
                    <p>{{ ch.handle || ch.channelID }}</p></ion-label
                  >
                </ion-item>
              } @else {
                <ion-item
                  routerLink="../new-channel"
                  [queryParams]="{ channel: ch.channelID }"
                  detail
                  data-test="pending"
                >
                  <ion-icon name="logo-youtube" slot="start" color="medium" />
                  <ion-label
                    >{{ ch.title }}
                    <p>{{ ch.handle || ch.channelID }}</p></ion-label
                  >
                  <ion-badge slot="end" color="warning">{{
                    ch.status === 'coowner_pending'
                      ? 'Co-owner request'
                      : 'Not verified'
                  }}</ion-badge>
                </ion-item>
              }
            } @empty {
              <ion-item lines="none" data-test="empty">
                <ion-label class="ion-text-wrap">
                  Connect your YouTube channel once: save its stream keys and
                  backgrounds, then go live from any linked Space.
                </ion-label>
              </ion-item>
            }
          } @else {
            <ion-item lines="none" data-test="loading"
              ><ion-skeleton-text animated style="width: 60%"
            /></ion-item>
          }
        </ion-list>
      </ion-card>
    </ion-content>
  `,
})
export class ChannelsPageComponent implements OnInit {
  private readonly api = inject(VideostreamingApiService);
  protected readonly backHref = spacePageUrl(inject(ActivatedRoute));
  protected readonly $channels = signal<readonly IChannelSummary[] | undefined>(
    undefined,
  );
  protected readonly $error = signal<string | undefined>(undefined);

  ngOnInit(): void {
    void this.load();
  }

  async load(): Promise<void> {
    this.$error.set(undefined);
    this.$channels.set(undefined);
    try {
      this.$channels.set(await this.api.myChannels());
    } catch (err) {
      this.$error.set(errorMessage(err));
    }
  }
}
