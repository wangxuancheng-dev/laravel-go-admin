import { describe, expect, it } from 'vite-plus/test';

import { sha256Hex, solveAltcha } from '@/lib/altcha';

describe('sha256Hex', () => {
    it('matches the standard test vectors, across block boundaries and in UTF-8', () => {
        expect(sha256Hex('')).toBe('e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855');
        expect(sha256Hex('abc')).toBe('ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad');
        expect(sha256Hex('abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq')).toBe(
            '248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1',
        );
        expect(sha256Hex('a'.repeat(1000))).toBe('41edece42d63e8d9bf515a9ba6932e1c20cbc9f5a5d134645adb5db1b9737ea3');
        expect(sha256Hex('中文')).toBe('72726d8818f693066ceb69afa364218b692e62ea92b385782363780f47529c21');
    });
});

describe('solveAltcha', () => {
    it('finds the number and encodes the token the server reads', async () => {
        const salt = 'abc?expires=4102444800';
        const challenge = {
            algorithm: 'SHA-256',
            challenge: sha256Hex(salt + 12345),
            maxnumber: 20000,
            salt,
            signature: 'sig',
        };

        const token = await solveAltcha(challenge);

        expect(JSON.parse(atob(token))).toEqual({
            algorithm: 'SHA-256',
            challenge: challenge.challenge,
            number: 12345,
            salt,
            signature: 'sig',
        });
    });

    it('stops when the page is left', async () => {
        const abort = new AbortController();
        abort.abort();
        const challenge = { algorithm: 'SHA-256', challenge: 'x', maxnumber: 10, salt: 's', signature: 'sig' };

        await expect(solveAltcha(challenge, abort.signal)).rejects.toThrow('Aborted');
    });
});
