import { Provider } from '@angular/core';

// The extension's single root register function: a host enables the whole
// extension by calling provideVideostreaming() once at bootstrap.
export function provideVideostreaming(): Provider[] {
  return [];
}
