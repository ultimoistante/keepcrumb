import { cubicOut } from 'svelte/easing';
import type { TransitionConfig } from 'svelte/transition';
import { clsx, type ClassValue } from 'clsx';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
    return twMerge(clsx(inputs));
}

type FlyAndScaleParams = { y?: number; x?: number; start?: number; duration?: number };

/** Entrance transition used by the shadcn-svelte overlays and menus. */
export function flyAndScale(node: Element, params: FlyAndScaleParams = { y: -8, x: 0, start: 0.95, duration: 150 }): TransitionConfig {
    const style = getComputedStyle(node);
    const transform = style.transform === 'none' ? '' : style.transform;
    const mix = (t: number, from: number, to: number) => from + (to - from) * t;

    return {
        duration: params.duration ?? 200,
        delay: 0,
        easing: cubicOut,
        css: (t) =>
            `transform: ${transform} translate3d(${mix(t, params.x ?? 0, 0)}px, ${mix(t, params.y ?? 5, 0)}px, 0) scale(${mix(t, params.start ?? 0.95, 1)}); opacity: ${t}`
    };
}
