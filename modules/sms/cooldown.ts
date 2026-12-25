import type { AltchaChallenge } from '@/lib/altcha';

/** The captcha props the server sends a section that asks for a code (captcha.PageProps). */
export type CaptchaProps = {
    captcha_enabled?: boolean;
    captcha_driver?: string;
    captcha_site_key?: string;
    captcha_challenge?: AltchaChallenge;
};
