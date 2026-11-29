import { useTranslation } from 'react-i18next';
import { useDailyVisitCounter } from '../../hooks/useDailyVisitCounter';
import { Users } from 'lucide-react';

export default function DailyVisitCounter() {
    const { t } = useTranslation();
    const visitCount = useDailyVisitCounter();

    return (
        <div className="flex items-center gap-1.5 text-xs font-medium text-muted-foreground">
            <Users className="w-3.5 h-3.5 text-primary" />
            <span>{t('footer.dailyVisits')}:</span>
            <span className="font-bold text-foreground">{visitCount}</span>
        </div>
    );
}
