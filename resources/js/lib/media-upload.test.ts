import { describe, expect, it } from 'vite-plus/test';

import { mediaRefIds, nameForRecord } from '@/lib/media-upload';

const now = new Date(2026, 11, 6, 9, 5, 7);

function image(name: string) {
    return new File(['x'], name, { type: 'image/png' });
}

describe('nameForRecord', () => {
    it('names a pasted image after the record and uses the title as alt text', () => {
        const named = nameForRecord(image('image.png'), '  Spring: launch / recap ', now);
        expect(named.file.name).toBe('Spring launch recap-20261206-090507.png');
        expect(named.file.type).toBe('image/png');
        expect(named.alt).toBe('Spring launch recap');
    });

    it('renames screenshot tool names too', () => {
        for (const name of [
            'Screenshot 2026-12-06 at 09.05.07.PNG',
            '截图20261206.jpg',
            'IMG_1234.jpeg',
            'image (2).png',
        ]) {
            expect(nameForRecord(image(name), 'Recap', now).alt).toBe('Recap');
        }
    });

    it('keeps names that say something, and names without a title', () => {
        const kept = image('images-of-the-team.png');
        expect(nameForRecord(kept, 'Recap', now)).toEqual({ file: kept });
        const untitled = image('image.png');
        expect(nameForRecord(untitled, '   ', now)).toEqual({ file: untitled });
    });
});

describe('mediaRefIds', () => {
    it('lists each referenced id once, in order', () => {
        expect(mediaRefIds('![a](media:3) ![b](media:1) ![c](media:3) [x](https://e.test)')).toEqual([3, 1]);
    });
});
