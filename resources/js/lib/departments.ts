import type { DataScope, Department } from '@/types';

/** English labels for data scopes; translate them with t(). */
export const dataScopeLabels: Record<DataScope, string> = {
    all: 'All data',
    department_tree: 'Their department and the ones under it',
    department: 'Their department only',
    self: 'Only their own',
};

export type DepartmentRow = { department: Department; depth: number };

/**
 * Departments in tree order with their depth. A department whose parent isn't
 * in the list (outside a limited data scope) starts a tree of its own.
 */
export function departmentRows(departments: Department[]): DepartmentRow[] {
    const ids = new Set(departments.map(({ id }) => id));
    const children = new Map<number | null, Department[]>();
    for (const department of departments) {
        const parent = department.parent_id !== null && ids.has(department.parent_id) ? department.parent_id : null;
        children.set(parent, [...(children.get(parent) ?? []), department]);
    }

    const rows: DepartmentRow[] = [];
    const walk = (parent: number | null, depth: number) => {
        for (const department of children.get(parent) ?? []) {
            rows.push({ department, depth });
            walk(department.id, depth + 1);
        }
    };
    walk(null, 0);
    return rows;
}

/** Select options for departments, indented to show the tree. */
export function departmentOptions(departments: Department[], exclude?: (department: Department) => boolean) {
    return departmentRows(departments)
        .filter(({ department }) => !exclude?.(department))
        .map(({ department, depth }) => ({
            value: String(department.id),
            label: `${'　'.repeat(depth)}${department.name}`,
        }));
}
