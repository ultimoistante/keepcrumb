/** A single path segment: no separators, no leading dots. */
export function safeFileName(name: string): string {
    return name.replace(/[/\\\x00-\x1f]+/g, '_').replace(/^\.+/, '') || 'attachment';
}

export function toBase64(blob: Blob): Promise<string> {
    return new Promise((resolve, reject) => {
        const reader = new FileReader();
        reader.onerror = () => reject(reader.error);
        reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '');
        reader.readAsDataURL(blob);
    });
}
