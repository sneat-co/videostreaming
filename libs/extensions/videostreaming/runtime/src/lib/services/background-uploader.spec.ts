import { TestBed } from '@angular/core/testing';
import { SneatApiService } from '@sneat/api';
import { of } from 'rxjs';
import { vi } from 'vitest';
import {
  BACKGROUND_UPLOADER,
  MediaBackgroundUploader,
  checkBackgroundFile,
} from './background-uploader';

class FakeXHR {
  static status = 200;
  static fail = false;
  upload: {
    onprogress?: (e: {
      lengthComputable: boolean;
      loaded: number;
      total: number;
    }) => void;
  } = {};
  onload?: () => void;
  onerror?: () => void;
  status = 0;
  open = vi.fn();
  setRequestHeader = vi.fn();
  send() {
    this.upload.onprogress?.({ lengthComputable: true, loaded: 5, total: 10 });
    this.upload.onprogress?.({ lengthComputable: false, loaded: 0, total: 0 });
    this.status = FakeXHR.status;
    if (FakeXHR.fail) this.onerror?.();
    else this.onload?.();
  }
}

describe('background uploader', () => {
  const post = vi.fn();
  const png = new File([new Uint8Array([1, 2, 3])], 'wall.png', {
    type: 'image/png',
  });
  // jsdom's File has no arrayBuffer()
  Object.defineProperty(png, 'arrayBuffer', {
    value: async () => new Uint8Array([1, 2, 3]).buffer,
  });

  beforeEach(() => {
    post.mockReset();
    post.mockImplementation((name: string) =>
      of(
        name === 'media/uploads'
          ? {
              mediaID: 'm_1',
              uploadURL: 'https://up',
              uploadMethod: 'POST',
              uploadHeaders: {},
            }
          : {},
      ),
    );
    FakeXHR.status = 200;
    FakeXHR.fail = false;
    vi.stubGlobal('XMLHttpRequest', FakeXHR);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({
        ok: true,
        headers: { get: () => 'https://session' },
      }),
    );
    TestBed.configureTestingModule({
      providers: [{ provide: SneatApiService, useValue: { post } }],
    });
  });

  afterEach(() => vi.unstubAllGlobals());

  it('checks type and size', () => {
    expect(checkBackgroundFile(png)).toBeUndefined();
    expect(
      checkBackgroundFile(new File([], 'a.webp', { type: 'image/webp' })),
    ).toContain('JPEG or PNG');
    const big = { type: 'image/jpeg', size: 8 * 1024 * 1024 + 1 } as File;
    expect(checkBackgroundFile(big)).toContain('8 MB');
  });

  it('uploads public, finalizes, and does not link', async () => {
    const uploader = TestBed.inject(BACKGROUND_UPLOADER);
    expect(uploader).toBeInstanceOf(MediaBackgroundUploader);
    const progress: number[] = [];
    expect(await uploader.upload(png, (p) => progress.push(p))).toBe('m_1');
    expect(progress).toEqual([50]);
    expect(post.mock.calls.map((c) => c[0])).toEqual([
      'media/uploads',
      'media/uploads/finalize',
    ]);
    expect(post.mock.calls[0][1]).toMatchObject({
      access: 'public',
      contentType: 'image/png',
      size: 3,
    });
    expect(post.mock.calls[1][1].sha256).toHaveLength(64);
  });

  it('fails clearly', async () => {
    const uploader = TestBed.inject(BACKGROUND_UPLOADER);
    await expect(
      uploader.upload(new File([], 'a.gif', { type: 'image/gif' })),
    ).rejects.toThrow('JPEG or PNG');
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue({ ok: false, headers: { get: () => null } }),
    );
    await expect(uploader.upload(png)).rejects.toThrow('could not start');
    vi.stubGlobal(
      'fetch',
      vi
        .fn()
        .mockResolvedValue({ ok: true, headers: { get: () => 'https://s' } }),
    );
    FakeXHR.status = 500;
    await expect(uploader.upload(png)).rejects.toThrow('upload failed');
    FakeXHR.fail = true;
    await expect(uploader.upload(png)).rejects.toThrow('upload failed');
  });
});
