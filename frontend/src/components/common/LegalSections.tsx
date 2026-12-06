import { useTranslation } from 'react-i18next';

export interface LegalSection {
    key: string;
    itemCount: number;
}

export const TERMS_SECTIONS: LegalSection[] = [
    { key: 'about', itemCount: 2 },
    { key: 'account', itemCount: 2 },
    { key: 'userContent', itemCount: 3 },
    { key: 'prohibited', itemCount: 5 },
    { key: 'removal', itemCount: 3 },
    { key: 'report', itemCount: 3 },
    { key: 'disclaimer', itemCount: 2 },
    { key: 'changes', itemCount: 1 },
];

export const PRIVACY_SECTIONS: LegalSection[] = [
    { key: 'about', itemCount: 2 },
    { key: 'collected', itemCount: 6 },
    { key: 'purpose', itemCount: 5 },
    { key: 'googleCalendar', itemCount: 6 },
    { key: 'browserStorage', itemCount: 3 },
    { key: 'thirdParties', itemCount: 4 },
    { key: 'retention', itemCount: 4 },
    { key: 'rights', itemCount: 2 },
    { key: 'security', itemCount: 2 },
    { key: 'changes', itemCount: 1 },
];

export default function LegalSections({ doc, sections }: { doc: 'terms' | 'privacy'; sections: LegalSection[] }) {
    const { t } = useTranslation();

    return (
        <ol className="flex flex-col gap-4">
            {sections.map(({ key, itemCount }, index) => (
                <li key={key}>
                    <h3 className="text-sm font-semibold text-foreground">
                        {index + 1}. {t(`${doc}.sections.${key}.title`)}
                    </h3>
                    <ul className="mt-1.5 list-disc space-y-1 pl-5 text-sm text-muted-foreground">
                        {Array.from({ length: itemCount }, (_, i) => (
                            <li key={i}>{t(`${doc}.sections.${key}.item${i + 1}`)}</li>
                        ))}
                    </ul>
                </li>
            ))}
        </ol>
    );
}
