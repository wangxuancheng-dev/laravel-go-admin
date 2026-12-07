import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vite-plus/test';

import { QrCode } from '@/components/qr-code';

describe('QrCode', () => {
    afterEach(cleanup);

    it('draws the value as an inline image, with no outside service', async () => {
        render(
            <QrCode value="otpauth://totp/App:a%40example.com?secret=JBSWY3DPEHPK3PXP" label="Authenticator QR code" />,
        );

        const image = await screen.findByAltText('Authenticator QR code');
        expect(image.getAttribute('src')).toMatch(/^data:image\/png;base64,/);
    });
});
