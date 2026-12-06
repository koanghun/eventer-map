import { useTranslation } from 'react-i18next';
import { BadgeCheck, ChevronDown, Compass, FilePen, Heart, PlusCircle, ShieldAlert, Sparkles, type LucideIcon } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '../ui/dialog';
import ContactLinks from './ContactLinks';

const GUIDE_SECTIONS: { key: string; icon: LucideIcon; itemCount: number }[] = [
    { key: 'basics', icon: Compass, itemCount: 3 },
    { key: 'register', icon: PlusCircle, itemCount: 3 },
    { key: 'credit', icon: BadgeCheck, itemCount: 4 },
    { key: 'modRequest', icon: FilePen, itemCount: 3 },
    { key: 'personal', icon: Heart, itemCount: 3 },
    { key: 'points', icon: Sparkles, itemCount: 4 },
    { key: 'rules', icon: ShieldAlert, itemCount: 3 },
];

interface GuideDialogProps {
    open: boolean;
    onOpenChange: (open: boolean) => void;
}

export default function GuideDialog({ open, onOpenChange }: GuideDialogProps) {
    const { t } = useTranslation();

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-xl bg-background text-foreground">
                <DialogHeader>
                    <DialogTitle className="text-xl font-bold">{t('guide.title')}</DialogTitle>
                    <DialogDescription>{t('guide.description')}</DialogDescription>
                </DialogHeader>

                <div className="flex flex-col gap-2">
                    {GUIDE_SECTIONS.map(({ key, icon: Icon, itemCount }, index) => (
                        <details
                            key={key}
                            open={index === 0}
                            className="group rounded-xl border border-border bg-muted/30 open:bg-muted/50"
                        >
                            <summary className="flex cursor-pointer list-none items-center gap-3 px-4 py-3 font-semibold [&::-webkit-details-marker]:hidden">
                                <Icon className="w-4 h-4 shrink-0 text-primary" aria-hidden="true" />
                                <span className="flex-1">{t(`guide.sections.${key}.title`)}</span>
                                <ChevronDown className="w-4 h-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180" aria-hidden="true" />
                            </summary>
                            <ul className="list-disc space-y-1.5 pb-3 pl-11 pr-4 text-sm text-muted-foreground">
                                {Array.from({ length: itemCount }, (_, i) => (
                                    <li key={i}>{t(`guide.sections.${key}.item${i + 1}`)}</li>
                                ))}
                            </ul>
                        </details>
                    ))}
                </div>

                <div className="border-t border-border pt-3">
                    <p className="mb-1.5 text-xs font-medium text-muted-foreground">{t('guide.contact')}</p>
                    <ContactLinks onNavigate={() => onOpenChange(false)} />
                </div>
            </DialogContent>
        </Dialog>
    );
}
