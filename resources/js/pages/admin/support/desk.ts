import type { ChatMessage } from '@/components/chat-thread';
import type { Translate } from '@/lib/i18n';

import type { ChatFacts } from './VisitorAbout';

export type Conversation = ChatFacts & {
    id: number;
    visitor_name: string;
    visitor_email: string;
    visitor_language: string;
    agent_id: number | null;
    status: string;
    tag: string | null;
    last_message_at: string | null;
    awaiting_since: string | null;
    visitor_read_at: string | null;
    agent?: { id: number; name: string };
    tenant?: { id: number; name: string };
    requester_id: number | null;
};

export type Thread = Conversation & {
    messages: ChatMessage[];
    has_older: boolean;
    recall_minutes: number;
    edit_minutes: number;
};

export type Status = 'available' | 'busy' | 'offline';

export type Agent = { id: number; name: string; online: boolean; status: Status; open: number };

export function statusLabels(t: Translate): Record<Status, string> {
    return { available: t('Taking chats'), busy: t('Busy'), offline: t('Offline') };
}

/** A chat a signed-in member started; on the platform the requester is a tenant's user instead. */
export function isMember(c: Conversation) {
    return c.requester_id !== null && !c.tenant;
}
