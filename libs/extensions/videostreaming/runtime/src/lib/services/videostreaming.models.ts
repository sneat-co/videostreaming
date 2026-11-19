// Wire shapes of the videostreaming HTTP API (backend dto4videostreaming).
// Nothing here ever carries a saved stream key: the API is write-only.

export type Orientation = 'landscape' | 'portrait';

export interface IBackgroundChoice {
  readonly preset?: string;
  readonly backgroundID?: string;
}

export interface IBackgroundOption {
  readonly id: string;
  readonly title: string;
  readonly landscapeURL: string;
  readonly portraitURL: string;
  readonly thumbURL?: string;
  readonly preset?: boolean;
}

export interface IDestinationView {
  readonly id: string;
  readonly platform: string;
  readonly orientation: Orientation;
  readonly label?: string;
  readonly ingestURL: string;
  readonly keyLast4?: string;
  readonly keyVersion: number;
  readonly updatedAt: string;
  readonly updatedByUserID: string;
  readonly lastUsedAt?: string;
}

export interface ILinkedSpace {
  readonly spaceID: string;
  readonly linkedAt: string;
  readonly linkedByUserID: string;
}

export interface IChannelView {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  readonly status: 'pending' | 'verified';
  readonly verifiedAt?: string;
  readonly ownerUserIDs: readonly string[];
  readonly spaces: readonly ILinkedSpace[];
  readonly destinations: readonly IDestinationView[];
  readonly backgrounds: readonly IBackgroundOption[];
  readonly presets: readonly IBackgroundOption[];
  readonly default: IBackgroundChoice;
  readonly verticalByDefault: boolean;
  readonly defaultDestinations: {
    readonly landscape?: readonly string[];
    readonly portrait?: string;
  };
}

export interface IClaimView {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  readonly code: string;
  readonly expiresAt: string;
}

export interface IChannelSummary {
  readonly platform: string;
  readonly channelID: string;
  readonly title: string;
  readonly handle?: string;
  readonly status: 'pending' | 'verified' | 'coowner_pending';
  readonly claim?: IClaimView;
}

export interface ISaveDestinationRequest {
  readonly channelID: string;
  readonly destinationID?: string;
  readonly orientation: Orientation;
  readonly label?: string;
  readonly ingestURL: string;
  readonly key: string;
}

export const YOUTUBE_INGEST_URL = 'rtmp://a.rtmp.youtube.com/live2';
