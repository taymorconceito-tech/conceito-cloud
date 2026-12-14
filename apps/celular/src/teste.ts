import { cleanup } from '@testing-library/react';
import { afterEach } from 'vitest';

// O jsdom ainda não abre <dialog>.
HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true;
};
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false;
};

// Nem rola a página. No Chrome novo, rolar devolve uma Promise.
window.scrollTo = (() => Promise.resolve()) as unknown as typeof window.scrollTo;

afterEach(cleanup);
