import type { ComponentType } from 'react';

/** A part a module adds to a console page, as the server sends it (module.SectionProps). */
export type Section = { module: string; label?: string; props: Record<string, unknown> };

// Each plugin keeps its sections beside its Go code, in
// modules/<module>/<page>.tsx, so removing its directory removes them.
const components = import.meta.glob<{ default: ComponentType<Record<string, unknown>> }>('/modules/*/*.tsx', {
    eager: true,
});

/** Stable page-anchor id for a module section (e.g. settings-sms). */
export function moduleSectionId(page: string, moduleName: string) {
    return `${page}-${moduleName}`;
}

export function ModuleSections({ page, sections }: { page: string; sections: Section[] }) {
    return sections.map(({ module, props }) => {
        const Component = components[`/modules/${module}/${page}.tsx`]?.default;
        if (!Component) {
            return null;
        }
        return (
            <div key={module} id={moduleSectionId(page, module)} className="scroll-mt-20">
                <Component {...props} />
            </div>
        );
    });
}
