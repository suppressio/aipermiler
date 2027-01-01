// renderer/offers.ts — the manual offers of an account in Settings (#548): an offer
// that has ended is not listed anymore. The draft drops them when the settings are
// loaded, so every remaining offer keeps its index in the account's array and a field
// error of the service (accounts[i].offers[j].field) marks the right row; the next
// save stores the list without them. Safe: every read made while the offer was in
// hand recorded its end in the history (docs/PACING.md D-3.40), and with no read in
// hand nothing was recorded for it — the core's test
// TestEndedManualOfferDroppedFromTheInputChangesNothing proves that an ended offer
// leaving the input changes no snapshot.

import type { AccountConfig, Offer } from '../types/index';

/** Whether the offer has ended by `now` (an unparsable end never ends). */
export function offerEnded(offer: Offer, now: Date): boolean {
  if (offer.endsAt === null) return false;
  const end = new Date(offer.endsAt);
  return !Number.isNaN(end.getTime()) && end.getTime() <= now.getTime();
}

/**
 * The accounts without the manual offers that have ended: the same account objects
 * when nothing is dropped, new offers arrays otherwise.
 */
export function dropEndedOffers(accounts: AccountConfig[], now: Date): AccountConfig[] {
  return accounts.map((account) => {
    const active = account.offers.filter((offer) => !offerEnded(offer, now));
    return active.length === account.offers.length ? account : { ...account, offers: active };
  });
}
