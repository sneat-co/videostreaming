import { HttpErrorResponse, HttpParams } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';
import {
  IBackgroundChoice,
  IBackgroundOption,
  IChannelSummary,
  IChannelView,
  IClaimView,
  IDestinationView,
  ISaveDestinationRequest,
} from './videostreaming.models';

const prefix = 'videostreaming/';

// The fixed product copy for each server error code. The server never sends
// details, so neither do we.
const messages: Record<string, string> = {
  bad_request: 'Check the fields and try again.',
  unauthorized: 'Sign in again to continue.',
  forbidden: 'You do not have access to this channel.',
  not_found: 'It is already gone. Refresh to see the latest.',
  channel_not_found: 'We could not find that YouTube channel.',
  channel_already_verified: 'You already own this channel.',
  too_many_requests: 'Wait a few seconds, then verify again.',
  claim_not_found: 'Start again: get a new code.',
  claim_expired: 'The code expired. Get a new code and paste it again.',
  code_not_in_description:
    'We did not find the code in the channel description yet. Save the description in YouTube Studio, wait a minute, then verify again.',
  limit_reached:
    'A limit was reached: 6 stream keys, 5 backgrounds or 5 owners per channel, 20 Spaces per channel, 5 channels per Space.',
  last_owner: 'A channel needs at least one owner.',
  background_invalid:
    'Use a JPEG or PNG of at least 1920x1080 (or 1080x1920), at most 4096 px on the long side and 8 MB.',
  youtube_unavailable: 'YouTube did not answer. Try again in a minute.',
  unavailable: 'Something went wrong on our side. Try again.',
};

/** A server error code, e.g. "claim_expired". */
export function errorCode(err: unknown): string {
  if (err instanceof HttpErrorResponse) {
    const code = (err.error as { error?: unknown } | null)?.error;
    return typeof code === 'string' ? code : 'unavailable';
  }
  return 'unavailable';
}

/** The product message for an API failure. */
export function errorMessage(err: unknown): string {
  return messages[errorCode(err)] ?? messages['unavailable'];
}

@Injectable({ providedIn: 'root' })
export class VideostreamingApiService {
  private readonly api = inject(SneatApiService);

  private get<T>(name: string, params?: Record<string, string>): Promise<T> {
    return firstValueFrom(
      this.api.get<T>(
        prefix + name,
        params ? new HttpParams({ fromObject: params }) : undefined,
      ),
    );
  }

  private post<T>(name: string, body: unknown): Promise<T> {
    return firstValueFrom(this.api.post<T>(prefix + name, body));
  }

  async myChannels(): Promise<readonly IChannelSummary[]> {
    return (await this.get<{ channels: IChannelSummary[] }>('my_channels'))
      .channels;
  }

  async channel(channelID: string): Promise<IChannelView> {
    return (await this.get<{ channel: IChannelView }>('channel', { channelID }))
      .channel;
  }

  async claim(channel: string): Promise<IClaimView> {
    return (
      await this.post<{ claim: IClaimView }>('claim_channel', { channel })
    ).claim;
  }

  async verify(channelID: string): Promise<IChannelView> {
    return (
      await this.post<{ channel: IChannelView }>('verify_channel', {
        channelID,
      })
    ).channel;
  }

  async deleteChannel(channelID: string): Promise<void> {
    await this.post('delete_channel', { channelID });
  }

  async linkSpace(channelID: string, spaceID: string): Promise<void> {
    await this.post('link_space', { channelID, spaceID });
  }

  async unlinkSpace(channelID: string, spaceID: string): Promise<void> {
    await this.post('unlink_space', { channelID, spaceID });
  }

  /** Saves or replaces a destination. The key travels once and is never returned. */
  async saveDestination(
    request: ISaveDestinationRequest,
  ): Promise<IDestinationView> {
    return (
      await this.post<{ destination: IDestinationView }>(
        'save_stream_destination',
        request,
      )
    ).destination;
  }

  async forgetDestination(
    channelID: string,
    destinationID: string,
  ): Promise<void> {
    await this.post('forget_stream_destination', { channelID, destinationID });
  }

  async addBackground(
    channelID: string,
    mediaID: string,
    title?: string,
  ): Promise<IBackgroundOption> {
    return (
      await this.post<{ background: IBackgroundOption }>('add_background', {
        channelID,
        mediaID,
        title,
      })
    ).background;
  }

  async deleteBackground(
    channelID: string,
    backgroundID: string,
  ): Promise<void> {
    await this.post('delete_background', { channelID, backgroundID });
  }

  async setDefaults(
    channelID: string,
    change: { background?: IBackgroundChoice; verticalByDefault?: boolean },
  ): Promise<void> {
    await this.post('set_channel_defaults', { channelID, ...change });
  }
}
