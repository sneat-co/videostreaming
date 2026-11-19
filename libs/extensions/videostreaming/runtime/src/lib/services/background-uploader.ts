import { Injectable, InjectionToken, inject } from '@angular/core';
import { SneatApiService } from '@sneat/api';
import { firstValueFrom } from 'rxjs';

/** Uploads one image to the shared media module WITHOUT linking it: the
 * videostreaming backend adds the link (target
 * videostreaming.channelBackground) when it records the background. */
export interface IBackgroundUploader {
  upload(file: File, onProgress?: (percent: number) => void): Promise<string>; // the mediaID
}

export const BACKGROUND_UPLOADER = new InjectionToken<IBackgroundUploader>(
  'videostreaming.BACKGROUND_UPLOADER',
  { providedIn: 'root', factory: () => inject(MediaBackgroundUploader) },
);

export const maxBackgroundBytes = 8 << 20;

/** Client-side pre-checks (the server repeats them on the finalized record). */
export function checkBackgroundFile(file: File): string | undefined {
  if (file.type !== 'image/jpeg' && file.type !== 'image/png') {
    return 'Choose a JPEG or PNG image.';
  }
  if (file.size > maxBackgroundBytes) {
    return 'The image is larger than 8 MB.';
  }
  return undefined;
}

interface IBeginUpload {
  readonly mediaID: string;
  readonly uploadURL: string;
  readonly uploadMethod: string;
  readonly uploadHeaders: Record<string, string>;
}

const sha256 = async (file: Blob): Promise<string> => {
  const hash = await crypto.subtle.digest('SHA-256', await file.arrayBuffer());
  return [...new Uint8Array(hash)]
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
};

/** The shared media upload flow (the same endpoints as @sneat/media's
 * MediaService: begin, resumable PUT, finalize), stopping before the link.
 * Follow-up: expose an upload-only method in @sneat/media and bind it here. */
@Injectable({ providedIn: 'root' })
export class MediaBackgroundUploader implements IBackgroundUploader {
  private readonly api = inject(SneatApiService);

  async upload(
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<string> {
    const problem = checkBackgroundFile(file);
    if (problem) throw new Error(problem);
    const begin = await firstValueFrom(
      this.api.post<IBeginUpload>('media/uploads', {
        requestID: crypto.randomUUID(),
        contentType: file.type,
        size: file.size,
        originalFilename: file.name,
        access: 'public',
      }),
    );
    const initiate = await fetch(begin.uploadURL, {
      method: begin.uploadMethod,
      headers: begin.uploadHeaders,
    });
    const session = initiate.ok ? initiate.headers.get('Location') : null;
    if (!session) throw new Error('The upload could not start. Try again.');
    await this.put(session, file, onProgress);
    await firstValueFrom(
      this.api.post('media/uploads/finalize', {
        mediaID: begin.mediaID,
        sha256: await sha256(file),
      }),
    );
    return begin.mediaID;
  }

  private put(
    url: string,
    file: File,
    onProgress?: (percent: number) => void,
  ): Promise<void> {
    return new Promise((resolve, reject) => {
      const xhr = new XMLHttpRequest();
      xhr.open('PUT', url);
      xhr.setRequestHeader('Content-Type', file.type);
      xhr.upload.onprogress = (e) => {
        if (e.lengthComputable)
          onProgress?.(Math.round((e.loaded / e.total) * 100));
      };
      xhr.onload = () =>
        xhr.status >= 200 && xhr.status < 300
          ? resolve()
          : reject(new Error('The upload failed. Try again.'));
      xhr.onerror = () => reject(new Error('The upload failed. Try again.'));
      xhr.send(file);
    });
  }
}
