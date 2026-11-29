import { Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Label } from '../ui/label';
import { cn } from '../../lib/utils';
import { RelatedLinkInputBadge, parseRelatedLink } from './RelatedLinkBadge';

interface RelatedLinksInputProps {
    label: string;
    links: string[];
    onChange: (links: string[]) => void;
    disabled?: boolean;
}

export function RelatedLinksInput({ label, links, onChange, disabled = false }: RelatedLinksInputProps) {
    const { t } = useTranslation();

    const handleLinkChange = (index: number, value: string) => {
        const next = [...links];
        next[index] = value;
        onChange(next);
    };

    const addLink = () => onChange([...links, '']);

    const removeLink = (index: number) => {
        if (links.length > 1) {
            onChange(links.filter((_, i) => i !== index));
        }
    };

    return (
        <div className="space-y-1.5 min-w-0">
            <Label className="text-xs font-bold text-muted-foreground">{label}</Label>
            {links.map((link, index) => {
                const hasKnownProvider = Boolean(parseRelatedLink(link)?.isKnownProvider);
                return (
                    <div key={index} className="flex items-center gap-2 min-w-0">
                        <div className="relative flex-1 min-w-0 flex items-center">
                            <Input
                                placeholder="https://..."
                                value={link}
                                onChange={(e) => handleLinkChange(index, e.target.value)}
                                className={cn(
                                    'h-8 text-xs bg-background border-input flex-1',
                                    hasKnownProvider && 'pr-28'
                                )}
                                disabled={disabled}
                            />
                            {hasKnownProvider && (
                                <RelatedLinkInputBadge
                                    url={link}
                                    className="absolute right-2"
                                />
                            )}
                        </div>
                        {links.length > 1 && (
                            <Button
                                type="button"
                                variant="ghost"
                                size="icon"
                                onClick={() => removeLink(index)}
                                className="shrink-0 w-7 h-7 text-muted-foreground hover:text-destructive"
                                disabled={disabled}
                            >
                                <Trash2 className="w-3.5 h-3.5" />
                            </Button>
                        )}
                    </div>
                );
            })}
            <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={addLink}
                className="h-8 w-full border-dashed text-xs text-muted-foreground hover:text-primary"
                disabled={disabled}
            >
                <Plus className="w-3.5 h-3.5 mr-1" /> {t('event.addLink', 'Add Link')}
            </Button>
        </div>
    );
}
