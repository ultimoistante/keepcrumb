/** Compact timestamp for note cards: time today, day and month this year, full date otherwise. */
export function shortDate(iso: string, now: Date = new Date(), locale?: string): string {
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return '';
    if (d.toDateString() === now.toDateString()) {
        return d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' });
    }
    const sameYear = d.getFullYear() === now.getFullYear();
    return d.toLocaleDateString(locale, { day: 'numeric', month: 'short', ...(sameYear ? {} : { year: 'numeric' }) });
}
