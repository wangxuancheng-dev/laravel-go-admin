import { describe, expect, it } from 'vitest';

import { departmentOptions, departmentRows } from '@/lib/departments';
import type { Department } from '@/types';

const dept = (id: number, parent_id: number | null, path: string, name = `D${id}`): Department => ({
    id,
    parent_id,
    name,
    path,
    position: 0,
});

describe('departmentRows', () => {
    it('lists children under their parent with their depth', () => {
        const rows = departmentRows([dept(1, null, '/1/'), dept(2, null, '/2/'), dept(3, 1, '/1/3/')]);
        expect(rows.map(({ department, depth }) => [department.id, depth])).toEqual([
            [1, 0],
            [3, 1],
            [2, 0],
        ]);
    });

    it('starts a tree at a department whose parent is out of view', () => {
        const rows = departmentRows([dept(4, 1, '/1/4/'), dept(5, 4, '/1/4/5/')]);
        expect(rows.map(({ department, depth }) => [department.id, depth])).toEqual([
            [4, 0],
            [5, 1],
        ]);
    });
});

describe('departmentOptions', () => {
    it('leaves out the departments the filter excludes', () => {
        const all = [dept(1, null, '/1/'), dept(2, 1, '/1/2/'), dept(3, null, '/3/')];
        const options = departmentOptions(all, (d) => d.path.startsWith('/1/'));
        expect(options.map(({ value }) => value)).toEqual(['3']);
    });
});
