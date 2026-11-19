import { provideVideostreaming } from './provide-videostreaming';

describe('provideVideostreaming', () => {
  it('returns a provider list', () => {
    expect(Array.isArray(provideVideostreaming())).toBe(true);
  });
});
