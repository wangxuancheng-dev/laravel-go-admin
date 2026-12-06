import { createColumnHelper } from '@tanstack/react-table';
import { useMemo } from 'react';

import { DataTable } from '@/components/data-table';
import { Page } from '@/components/page';
import { useT } from '@/lib/i18n';

type Day = { day: string; api: number };

const columnHelper = createColumnHelper<Day>();

export default function UsageShow({ days }: { days: Day[] }) {
    const t = useT();
    const columns = useMemo(
        () => [
            columnHelper.accessor('day', { header: t('Day (UTC)') }),
            columnHelper.accessor('api', { header: t('API requests') }),
        ],
        [t],
    );

    return (
        <Page title={t('Usage')}>
            <DataTable columns={columns} data={days} />
        </Page>
    );
}
