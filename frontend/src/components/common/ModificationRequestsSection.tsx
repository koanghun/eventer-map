import { useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Check, ChevronDown, ChevronUp, FileEdit, ImagePlus, Plus, ThumbsDown, ThumbsUp, Trash2, X } from 'lucide-react';
import { useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import type { TFunction } from 'i18next';
import { useAuth } from '../../context/AuthContext';
import { toast } from '../../store/useToastStore';
import { cn, formatLocalizedTime, getSafeImageUrl } from '../../lib/utils';
import { useObjectUrl } from '../../hooks/useObjectUrl';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import {
    getListModificationRequestsQueryKey,
    useApplyModificationRequest,
    useCreateArtistProfileImageModificationRequest,
    useCreateModificationRequest,
    useDeleteModificationRequest,
    useListModificationRequests,
    useVoteModificationRequestTrust,
} from '../../api/generated/modification-requests/modification-requests';
import { getGetEventsEventIdQueryKey, getGetEventsQueryKey } from '../../api/generated/events/events';
import { getGetArtistsArtistIdQueryKey, getGetArtistsQueryKey } from '../../api/generated/artists/artists';
import { getGetVenuesVenueIdQueryKey } from '../../api/generated/venues/venues';
import {
    getGetUsersMeFollowingArtistsEventsQueryKey,
    getGetUsersMeFollowingArtistsQueryKey,
} from '../../api/generated/user/user';
import type { ModificationEntityType, ModificationRequest } from '../../api/generated/model';
import LevelBadge from './LevelBadge';
import ProfileImageRightsNotice from './ProfileImageRightsNotice';

const MAX_PROFILE_IMAGE_SIZE = 5 * 1024 * 1024; // 5MB
const ALLOWED_IMAGE_TYPES = ['image/jpeg', 'image/png'];

interface ModificationRequestsSectionProps {
    entityType: ModificationEntityType;
    entityId: string;
    initialValues?: {
        title?: string;
        officialName?: string;
        hiragana?: string;
        disambiguation?: string;
        gender?: string;
        englishName?: string;
        address?: string;
        capacity?: number;
    };
    /** 기간 이벤트면 일정 필드를 시작일/개점/폐점 라벨로 표시합니다. */
    isPeriodEvent?: boolean;
    onProposeEdit?: () => void;
}

interface FieldDisplayEntry {
    key: string;
    label: string;
    value: string;
    imageUrl?: string | null;
}

function formatProposedTimeValue(val: unknown, language: string): string {
    if (val === null || val === undefined || val === '') return '-';
    if (typeof val === 'string') {
        const trimmed = val.trim();
        if (!trimmed) return '-';
        if (/^\d{2}:\d{2}$/.test(trimmed)) return trimmed;
        return formatLocalizedTime(trimmed, language) ?? trimmed;
    }
    return String(val);
}

function formatProposedEntries(
    entityType: ModificationEntityType,
    proposedData: Record<string, unknown> | undefined,
    t: TFunction,
    language: string,
    isPeriodEvent = false
): FieldDisplayEntry[] {
    if (!proposedData) return [];

    const entries: FieldDisplayEntry[] = [];
    const entriesSeen = new Set<string>();

    if (entityType === 'VENUE' && ('latitude' in proposedData || 'longitude' in proposedData)) {
        entriesSeen.add('latitude');
        entriesSeen.add('longitude');
        entries.push({
            key: 'coordinates',
            label: t('venueForm.fields.coordinates', 'Coordinates (Lat / Lng)'),
            value: `${proposedData.latitude ?? '-'}, ${proposedData.longitude ?? '-'}`,
        });
    }

    for (const [k, v] of Object.entries(proposedData)) {
        if (entriesSeen.has(k)) continue;
        if (k === 'venueName' && 'venueId' in proposedData) continue;
        if (k === 'artistNames' && 'artistIds' in proposedData) continue;

        let label = k;
        let value = typeof v === 'object' ? JSON.stringify(v) : String(v);
        let imageUrl: string | null | undefined;

        if (entityType === 'EVENT') {
            switch (k) {
                case 'title':
                    label = t('event.fields.title', 'Title');
                    value = String(v ?? '');
                    break;
                case 'date':
                    label = isPeriodEvent ? t('event.fields.startDate', 'Start Date') : t('event.fields.date', 'Date');
                    value = String(v ?? '');
                    break;
                case 'endDate':
                    label = t('event.fields.endDate', 'End Date');
                    value = String(v ?? '');
                    break;
                case 'openingTime':
                    label = t('event.fields.doorsOpen', 'Doors Open');
                    value = formatProposedTimeValue(v, language);
                    break;
                case 'startTime':
                    label = isPeriodEvent
                        ? t('event.fields.openTime', 'Opening Time')
                        : t('event.fields.startTime', 'Start Time');
                    value = formatProposedTimeValue(v, language);
                    break;
                case 'endTime':
                    label = isPeriodEvent
                        ? t('event.fields.closeTime', 'Closing Time')
                        : t('event.fields.endTime', 'End Time');
                    value = formatProposedTimeValue(v, language);
                    break;
                case 'venueId':
                    label = t('event.fields.venue', 'Venue');
                    value =
                        typeof proposedData.venueName === 'string' && proposedData.venueName.trim()
                            ? proposedData.venueName.trim()
                            : String(v ?? '');
                    break;
                case 'artistIds': {
                    label = t('event.fields.artists', 'Performers');
                    if (Array.isArray(proposedData.artistNames) && proposedData.artistNames.length > 0) {
                        value = proposedData.artistNames.map(String).join(', ');
                    } else if (Array.isArray(v)) {
                        value = v.length > 0 ? v.map(String).join(', ') : '-';
                    }
                    break;
                }
                case 'relatedLinks':
                    label = t('event.fields.relatedLinks', 'Related Links');
                    value = Array.isArray(v) ? (v.length > 0 ? v.map(String).join(', ') : '-') : String(v ?? '');
                    break;
                case 'category':
                    label = t('event.fields.category', 'Category');
                    value = t(`event.categories.${String(v)}`, String(v));
                    break;
                default:
                    break;
            }
        } else if (entityType === 'ARTIST') {
            switch (k) {
                case 'officialName':
                    label = t('artist.officialName', 'Official Name');
                    value = String(v ?? '');
                    break;
                case 'hiragana':
                    label = t('artist.hiragana', 'Hiragana');
                    value = String(v ?? '') || '-';
                    break;
                case 'disambiguation':
                    label = t('artist.disambiguation', 'Disambiguation');
                    value = String(v ?? '') || '-';
                    break;
                case 'gender':
                    label = t('artistForm.fields.gender', 'Gender');
                    value = t(`artistForm.fields.genderOptions.${String(v)}`, String(v));
                    break;
                case 'profileImageUrl':
                    label = t('artist.profileImage', 'Profile Image');
                    value = '';
                    imageUrl = getSafeImageUrl(typeof v === 'string' ? v : undefined);
                    break;
                default:
                    break;
            }
        } else {
            switch (k) {
                case 'officialName':
                    label = t('venue.officialName', 'Venue Name');
                    value = String(v ?? '');
                    break;
                case 'englishName':
                    label = t('venue.englishName', 'English Name');
                    value = String(v ?? '') || '-';
                    break;
                case 'address':
                    label = t('venue.address', 'Address');
                    value = String(v ?? '') || '-';
                    break;
                case 'capacity':
                    label = t('venue.capacity', 'Capacity');
                    value = String(v ?? '');
                    break;
                case 'relatedLinks':
                    label = t('event.fields.relatedLinks', 'Related Links');
                    value = Array.isArray(v) ? (v.length > 0 ? v.map(String).join(', ') : '-') : String(v ?? '');
                    break;
                default:
                    break;
            }
        }

        entries.push({ key: k, label, value, imageUrl });
    }

    return entries;
}

interface ModificationProposalFormProps {
    entityType: ModificationEntityType;
    entityId: string;
    initialValues?: ModificationRequestsSectionProps['initialValues'];
    onCreated: () => void;
    onPartialSuccess: () => void;
    onError: (err: unknown) => void;
}

function ModificationProposalForm({
    entityType,
    entityId,
    initialValues,
    onCreated,
    onPartialSuccess,
    onError,
}: ModificationProposalFormProps) {
    const { t } = useTranslation();
    const { isAuthenticated } = useAuth();
    const fileInputRef = useRef<HTMLInputElement>(null);

    const [title, setTitle] = useState(initialValues?.title ?? '');
    const [officialName, setOfficialName] = useState(initialValues?.officialName ?? '');
    const [hiragana, setHiragana] = useState(initialValues?.hiragana ?? '');
    const [disambiguation, setDisambiguation] = useState(initialValues?.disambiguation ?? '');
    const [gender, setGender] = useState(initialValues?.gender ?? '');
    const [profileImage, setProfileImage] = useState<File | undefined>(undefined);
    const previewUrl = useObjectUrl(profileImage);
    const [englishName, setEnglishName] = useState(initialValues?.englishName ?? '');
    const [address, setAddress] = useState(initialValues?.address ?? '');
    const [capacity, setCapacity] = useState(initialValues?.capacity ? String(initialValues.capacity) : '');
    const [reason, setReason] = useState('');

    const createMutation = useCreateModificationRequest();
    const createImageMutation = useCreateArtistProfileImageModificationRequest();
    const isSubmitting = createMutation.isPending || createImageMutation.isPending;

        const handleImageChange = (e: ChangeEvent<HTMLInputElement>) => {
            const file = e.target.files?.[0];
            if (!file) return;

            if (!ALLOWED_IMAGE_TYPES.includes(file.type)) {
                toast.error(t('artistForm.invalidImageType', 'Only JPG or PNG images are allowed.'));
                e.target.value = '';
                return;
            }

            if (file.size > MAX_PROFILE_IMAGE_SIZE) {
                toast.error(t('artistForm.imageTooLarge', 'Profile image must be 5MB or smaller.'));
                e.target.value = '';
                return;
            }

            setProfileImage(file);
        };

        const handleClearImage = () => {
            setProfileImage(undefined);
            if (fileInputRef.current) {
                fileInputRef.current.value = '';
            }
        };

        const handleSubmit = async (e: FormEvent) => {
            e.preventDefault();
            if (!isAuthenticated) {
                toast.info(t('common.loginRequired', 'Login is required.'));
                return;
            }
            const proposedData: Record<string, unknown> = {};
            if (entityType === 'EVENT') {
                if (title.trim() && title.trim() !== (initialValues?.title ?? '')) {
                    proposedData.title = title.trim();
                }
            } else if (entityType === 'ARTIST') {
                if (officialName.trim() && officialName.trim() !== (initialValues?.officialName ?? '')) {
                    proposedData.officialName = officialName.trim();
                }
                if (hiragana.trim() !== (initialValues?.hiragana ?? '')) {
                    proposedData.hiragana = hiragana.trim();
                }
                if (disambiguation.trim() !== (initialValues?.disambiguation ?? '')) {
                    proposedData.disambiguation = disambiguation.trim();
                }
                if (gender && gender !== (initialValues?.gender ?? '')) {
                    proposedData.gender = gender;
                }
            } else {
                if (officialName.trim() && officialName.trim() !== (initialValues?.officialName ?? '')) {
                    proposedData.officialName = officialName.trim();
                }
                if (englishName.trim() !== (initialValues?.englishName ?? '')) {
                    proposedData.englishName = englishName.trim();
                }
                if (address.trim() !== (initialValues?.address ?? '')) {
                    proposedData.address = address.trim();
                }
                const capNum = Number(capacity);
                if (capacity.trim() && !Number.isNaN(capNum) && capNum > 0 && capNum !== initialValues?.capacity) {
                    proposedData.capacity = capNum;
                }
            }

                const hasTextChanges = Object.keys(proposedData).length > 0;
                const hasImageChange = entityType === 'ARTIST' && Boolean(profileImage);

                if (!hasTextChanges && !hasImageChange) {
                    toast.info(t('modRequest.noChanges', 'No changes detected.'));
                    return;
                }

                const trimmedReason = reason.trim() || undefined;
                let anySucceeded = false;
                let anyApplied = false;

                try {
                    if (hasTextChanges) {
                        const res = await createMutation.mutateAsync({
                            data: {
                                entityType,
                                entityId,
                                proposedData,
                                reason: trimmedReason,
                            },
                        });
                        anySucceeded = true;
                        if (res?.status === 'APPLIED') {
                            anyApplied = true;
                        }
                    }

                    if (hasImageChange && profileImage) {
                        const res = await createImageMutation.mutateAsync({
                            artistId: entityId,
                            data: {
                                profileImage,
                                reason: trimmedReason,
                            },
                        });
                        anySucceeded = true;
                        if (res?.status === 'APPLIED') {
                            anyApplied = true;
                        }
                    }

                    onCreated();
                    toast.success(
                        anyApplied
                            ? t('modRequest.applied', 'Modification request applied.')
                            : t('modRequest.created', 'Modification request submitted.')
                    );
                } catch (err) {
                    if (anySucceeded) {
                        onPartialSuccess();
                    }
                    onError(err);
                }
            };

            return (
                <form onSubmit={handleSubmit} className="space-y-2 rounded-md border border-border bg-background p-2.5 min-w-0">
                    {entityType === 'EVENT' && (
                        <div>
                            <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                                {t('event.title', 'Event Title')}
                            </label>
                            <Input value={title} onChange={(e) => setTitle(e.target.value)} className="h-8 text-xs" />
                        </div>
                    )}
                    {entityType === 'ARTIST' && (
                        <>
                            <div>
                                <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                                    {t('artist.officialName', 'Official Name')}
                                </label>
                                <Input value={officialName} onChange={(e) => setOfficialName(e.target.value)} className="h-8 text-xs" />
                            </div>
                            <div className="grid grid-cols-2 gap-2">
                                <div className="min-w-0">
                                    <label className="block truncate text-[11px] font-medium text-muted-foreground mb-1">
                                        {t('artist.hiragana', 'Hiragana')}
                                    </label>
                                    <Input value={hiragana} onChange={(e) => setHiragana(e.target.value)} className="h-8 text-xs" />
                                </div>
                                <div className="min-w-0">
                                    <label className="block truncate text-[11px] font-medium text-muted-foreground mb-1">
                                        {t('artist.disambiguation', 'Disambiguation')}
                                    </label>
                                    <Input value={disambiguation} onChange={(e) => setDisambiguation(e.target.value)} className="h-8 text-xs" />
                                </div>
                            </div>
                            <div>
                                <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                                    {t('artistForm.fields.gender', 'Gender')}
                                </label>
                                <div className="grid grid-cols-4 gap-1.5">
                                    {(['FEMALE', 'MALE', 'MIXED', 'UNKNOWN'] as const).map((g) => (
                                        <Button
                                            key={g}
                                            type="button"
                                            size="sm"
                                            variant={gender === g ? 'default' : 'outline'}
                                            className="h-7 text-xs min-w-0"
                                            onClick={() => setGender(g)}
                                            disabled={isSubmitting}
                                        >
                                            {t(`artistForm.fields.genderOptions.${g}`, g)}
                                        </Button>
                                    ))}
                                </div>
                            </div>
                            <div className="space-y-1 min-w-0">
                                <div className="flex flex-wrap items-center justify-between gap-x-2 gap-y-0.5">
                                    <label
                                        htmlFor="mod-request-artist-profile-image"
                                        className="text-[11px] font-medium text-muted-foreground"
                                    >
                                        {t('artistForm.fields.profileImage', 'Profile Image (Optional)')}
                                    </label>
                                    <span className="text-[10px] text-muted-foreground">
                                        {t('artistForm.fields.profileImageHint', 'JPG, PNG only / Max 5MB')}
                                    </span>
                                </div>
                                <ProfileImageRightsNotice />
                                <input
                                    ref={fileInputRef}
                                    id="mod-request-artist-profile-image"
                                    type="file"
                                    accept="image/jpeg,image/png"
                                    onChange={handleImageChange}
                                    className="hidden"
                                    disabled={isSubmitting}
                                />
                                {profileImage && previewUrl ? (
                                    <div className="flex items-center justify-between gap-2 p-1.5 rounded-md border border-border bg-muted/30 min-w-0">
                                        <div className="flex items-center gap-2 min-w-0 flex-1">
                                            <img
                                                src={previewUrl}
                                                alt={officialName || 'Preview'}
                                                className="w-7 h-7 rounded-full object-cover border border-border shrink-0"
                                            />
                                            <span className="text-xs truncate text-foreground" title={profileImage.name}>
                                                {profileImage.name}
                                            </span>
                                        </div>
                                        <Button
                                            type="button"
                                            variant="ghost"
                                            size="icon"
                                            onClick={handleClearImage}
                                            disabled={isSubmitting}
                                            className="h-6 w-6 shrink-0 text-muted-foreground hover:text-destructive"
                                            title={t('common.cancel', 'Cancel')}
                                            aria-label={t('common.cancel', 'Cancel')}
                                        >
                                            <X className="w-3.5 h-3.5" />
                                        </Button>
                                    </div>
                                ) : (
                                    <Button
                                        type="button"
                                        variant="outline"
                                        size="sm"
                                        onClick={() => fileInputRef.current?.click()}
                                        disabled={isSubmitting}
                                        className="h-7 w-full border-dashed text-xs text-muted-foreground hover:text-primary"
                                    >
                                        <ImagePlus className="w-3.5 h-3.5 mr-1.5" />
                                        {t('artistForm.fields.selectImage', 'Select Image')}
                                    </Button>
                                )}
                            </div>
                        </>
                    )}
                    {entityType === 'VENUE' && (
                        <>
                            <div>
                                <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                                    {t('venue.officialName', 'Venue Name')}
                                </label>
                                <Input value={officialName} onChange={(e) => setOfficialName(e.target.value)} className="h-8 text-xs" />
                            </div>
                            <div>
                                <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                                    {t('venue.englishName', 'English Name')}
                                </label>
                                <Input value={englishName} onChange={(e) => setEnglishName(e.target.value)} className="h-8 text-xs" />
                            </div>
                            <div className="grid grid-cols-2 gap-2">
                                <div className="min-w-0">
                                    <label className="block truncate text-[11px] font-medium text-muted-foreground mb-1">
                                        {t('venue.address', 'Address')}
                                    </label>
                                    <Input value={address} onChange={(e) => setAddress(e.target.value)} className="h-8 text-xs" />
                                </div>
                                <div className="min-w-0">
                                    <label className="block truncate text-[11px] font-medium text-muted-foreground mb-1">
                                        {t('venue.capacity', 'Capacity')}
                                    </label>
                                    <Input type="number" value={capacity} onChange={(e) => setCapacity(e.target.value)} className="h-8 text-xs" />
                                </div>
                            </div>
                        </>
                    )}
                    <div>
                        <label className="block text-[11px] font-medium text-muted-foreground mb-1">
                            {t('modRequest.reason', 'Reason')}
                        </label>
                        <Input
                            value={reason}
                            onChange={(e) => setReason(e.target.value)}
                            placeholder={t('modRequest.reasonPlaceholder', 'Explain why this change is needed')}
                            className="h-8 text-xs"
                        />
                    </div>
                    <div className="flex justify-end">
                            <Button type="submit" size="sm" className="h-7 text-xs" disabled={isSubmitting}>
                                {t('modRequest.submit', 'Submit Request')}
                            </Button>
                    </div>
                </form>
            );
        }

        function ModificationRequestsContent({
            entityType,
            entityId,
            initialValues,
            isPeriodEvent,
            onProposeEdit,
        }: ModificationRequestsSectionProps) {
            const { t, i18n } = useTranslation();
            const { isAuthenticated, user } = useAuth();
            const queryClient = useQueryClient();

            // 기본적으로 접혀서 보이지 않도록 false로 초기화
            const [isExpanded, setIsExpanded] = useState(false);
            const [showForm, setShowForm] = useState(false);

            const { data, isLoading } = useListModificationRequests(
                {
                    entityType,
                    entityId,
                    status: 'PENDING',
                },
                {
                    query: {
                        enabled: Boolean(entityId),
                    },
                }
            );

            const invalidateAll = () => {
                queryClient.invalidateQueries({
                    queryKey: getListModificationRequestsQueryKey({ entityType, entityId, status: 'PENDING' }),
                });
                if (entityType === 'EVENT') {
                    queryClient.invalidateQueries({ queryKey: getGetEventsEventIdQueryKey(entityId) });
                    queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
                    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
                } else if (entityType === 'ARTIST') {
                    queryClient.invalidateQueries({ queryKey: getGetArtistsArtistIdQueryKey(entityId) });
                    queryClient.invalidateQueries({ queryKey: getGetArtistsQueryKey() });
                    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsQueryKey() });
                    queryClient.invalidateQueries({ queryKey: getGetUsersMeFollowingArtistsEventsQueryKey() });
                    queryClient.invalidateQueries({ queryKey: getGetEventsQueryKey() });
                } else {
                    queryClient.invalidateQueries({ queryKey: getGetVenuesVenueIdQueryKey(entityId) });
                    queryClient.invalidateQueries({ queryKey: ['/venues'] });
                }
            };

            const onError = (err: unknown) => {
                toast.apiError(err, t('modRequest.actionFailed', 'Failed to process request.'));
            };

            const voteMutation = useVoteModificationRequestTrust({
                mutation: {
                    onSuccess: (updatedReq) => {
                        invalidateAll();
                        if (updatedReq.status === 'APPLIED') {
                            toast.success(t('modRequest.appliedByCredit', 'Credit threshold reached. Data has been updated.'));
                        } else if (updatedReq.trustCount >= 5 && updatedReq.trustScore <= -5) {
                            toast.info(t('modRequest.rejectedByCredit', 'Modification request was removed due to low credit score.'));
                        }
                    },
                    onError,
                },
            });

            const deleteMutation = useDeleteModificationRequest({
                mutation: {
                    onSuccess: () => {
                        invalidateAll();
                        toast.success(t('modRequest.deleted', 'Modification request deleted.'));
                    },
                    onError,
                },
            });

            const applyMutation = useApplyModificationRequest({
                mutation: {
                    onSuccess: () => {
                        invalidateAll();
                        toast.success(t('modRequest.applied', 'Modification request applied.'));
                    },
                    onError,
                },
            });

            const handleVote = (req: ModificationRequest, targetScore: 1 | -1) => {
                if (!isAuthenticated) {
                    toast.info(t('common.loginRequired', 'Login is required.'));
                    return;
                }
                if (user?.id && req.authorId === user.id) {
                    toast.info(t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.'));
                    return;
                }
                const nextScore = req.myTrustScore === targetScore ? 0 : targetScore;
                voteMutation.mutate({ requestId: req.id, data: { score: nextScore } });
            };

            const handleProposeClick = () => {
                if (onProposeEdit) {
                    onProposeEdit();
                    return;
                }
                setShowForm((v) => !v);
            };

            const requests = data?.requests ?? [];

            return (
                <div className="rounded-lg border border-border/70 bg-muted/10 p-2.5 space-y-2">
                    <div className="flex items-center justify-between gap-2">
                        <button
                            type="button"
                            onClick={() => setIsExpanded((v) => !v)}
                            aria-expanded={isExpanded}
                            className="flex items-center justify-between gap-2 flex-1 min-w-0 text-left group hover:opacity-85 transition-opacity cursor-pointer"
                            title={isExpanded ? t('entityInfo.collapse', 'Collapse') : t('entityInfo.expand', 'Expand')}
                        >
                            <div className="flex items-center gap-1.5 min-w-0">
                                <FileEdit className="w-3.5 h-3.5 text-primary shrink-0" />
                                <span className="text-xs font-semibold text-foreground truncate">
                                    {t('modRequest.title', 'Official Data Modification Requests')}
                                </span>
                                <span
                                    className={cn(
                                        'inline-flex items-center justify-center px-1.5 py-0.2 rounded-full text-[10px] font-bold tabular-nums shrink-0',
                                        requests.length > 0
                                            ? 'bg-primary/15 text-primary'
                                            : 'bg-muted text-muted-foreground'
                                    )}
                                >
                                    {requests.length}
                                </span>
                            </div>
                            <span className="inline-flex items-center gap-1 text-[11px] font-medium text-muted-foreground group-hover:text-foreground shrink-0">
                                <span>
                                    {isExpanded
                                        ? t('entityInfo.collapse', 'Collapse')
                                        : t('modRequest.collapsedHint', 'Expand')}
                                </span>
                                {isExpanded ? (
                                    <ChevronUp className="w-3.5 h-3.5" />
                                ) : (
                                    <ChevronDown className="w-3.5 h-3.5" />
                                )}
                            </span>
                        </button>
                    </div>

                    {isExpanded && (
                        <div className="space-y-2 pt-1 border-t border-border/50 animate-in fade-in duration-150">
                            {isAuthenticated && (
                                <div className="flex justify-end">
                                    <Button
                                        type="button"
                                        size="sm"
                                        variant="outline"
                                        className="h-7 px-2 text-xs gap-1"
                                        onClick={handleProposeClick}
                                    >
                                        {!onProposeEdit && showForm ? <X className="w-3 h-3" /> : <Plus className="w-3 h-3" />}
                                        <span>
                                            {!onProposeEdit && showForm
                                                ? t('common.cancel', 'Cancel')
                                                : t('modRequest.propose', 'Request Edit')}
                                        </span>
                                    </Button>
                                </div>
                            )}

                            {!onProposeEdit && showForm && (
                                <ModificationProposalForm
                                    entityType={entityType}
                                    entityId={entityId}
                                    initialValues={initialValues}
                                    onCreated={() => {
                                        invalidateAll();
                                        setShowForm(false);
                                    }}
                                    onPartialSuccess={invalidateAll}
                                    onError={onError}
                                />
                            )}

                            {isLoading ? (
                                <p className="text-[11px] text-muted-foreground">{t('common.loading', 'Loading...')}</p>
                            ) : requests.length === 0 ? (
                                <p className="text-[11px] text-muted-foreground">
                                    {t('modRequest.empty', 'No pending modification requests.')}
                                </p>
                            ) : (
                                <div className="space-y-2">
                                    {requests.map((req) => {
                                        const isMine = Boolean(user?.id && req.authorId === user.id);
                                        const isAdmin = user?.role === 'ADMIN';
                                        const displayEntries = formatProposedEntries(
                                            entityType,
                                            req.proposedData,
                                            t,
                                            i18n.language,
                                            isPeriodEvent
                                        );

                                        return (
                                            <div key={req.id} className="rounded-md border border-border/70 bg-background p-2 space-y-1.5">
                                                <div className="flex items-start justify-between gap-2">
                                                    <div className="min-w-0 flex-1 space-y-1">
                                                        <div className="space-y-0.5 text-xs">
                                                            {displayEntries.map((entry) => (
                                                                <div key={entry.key} className="min-w-0 break-words">
                                                                    <span className="font-semibold text-muted-foreground">
                                                                        {entry.label}:
                                                                    </span>{' '}
                                                                    {entry.imageUrl ? (
                                                                        <img
                                                                            src={entry.imageUrl}
                                                                            alt={entry.label}
                                                                            className="mt-1 w-12 h-12 rounded-full object-cover border border-border"
                                                                        />
                                                                    ) : (
                                                                        <span className="font-medium text-foreground">
                                                                            {entry.value}
                                                                        </span>
                                                                    )}
                                                                </div>
                                                            ))}
                                                        </div>
                                                        {req.reason && (
                                                            <p className="text-[11px] text-muted-foreground break-words">
                                                                {req.reason}
                                                            </p>
                                                        )}
                                                        <div className="flex items-center gap-1 text-[10px] text-muted-foreground/80 min-w-0">
                                                            {req.authorLevel != null && <LevelBadge level={req.authorLevel} isAdmin={req.authorIsAdmin} />}
                                                            <span className="truncate">
                                                                {req.authorDisplayName || t('common.anonymous', 'Anonymous')}
                                                            </span>
                                                        </div>
                                                    </div>
                                                    <div className="flex items-center gap-1 shrink-0">
                                                        {isAdmin && (
                                                            <Button
                                                                type="button"
                                                                size="sm"
                                                                variant="outline"
                                                                className="h-6 px-1.5 text-[11px] gap-0.5"
                                                                disabled={applyMutation.isPending}
                                                                onClick={() => applyMutation.mutate({ requestId: req.id })}
                                                                title={t('modRequest.applyNow', 'Apply Immediately (Admin)')}
                                                            >
                                                                <Check className="w-3 h-3" />
                                                            </Button>
                                                        )}
                                                        {(isMine || isAdmin) && (
                                                            <Button
                                                                type="button"
                                                                size="sm"
                                                                variant="ghost"
                                                                className="h-6 px-1.5 text-destructive hover:text-destructive"
                                                                disabled={deleteMutation.isPending}
                                                                onClick={() => deleteMutation.mutate({ requestId: req.id })}
                                                            >
                                                                <Trash2 className="w-3 h-3" />
                                                            </Button>
                                                        )}
                                                    </div>
                                                </div>

                                                <div className="flex flex-wrap items-center justify-between gap-2 pt-1 border-t border-border/50">
                                                    <div className="flex items-center gap-1.5 text-[11px] min-w-0">
                                                        <span className="text-muted-foreground">{t('modRequest.trustScore', 'Trust Score')}:</span>
                                                        <span
                                                            className={cn(
                                                                'font-bold tabular-nums',
                                                                req.trustScore > 0
                                                                    ? 'text-emerald-600 dark:text-emerald-400'
                                                                    : req.trustScore < 0
                                                                        ? 'text-destructive'
                                                                        : 'text-muted-foreground'
                                                            )}
                                                        >
                                                            {req.trustScore > 0 ? `+${req.trustScore}` : req.trustScore}
                                                        </span>
                                                        <span className="text-muted-foreground tabular-nums">
                                                            / {t('modRequest.requiredTrustScore', { score: req.requiredTrustScore, defaultValue: '+{{score}} required' })}
                                                        </span>
                                                        <span className="text-muted-foreground">({req.trustCount})</span>
                                                    </div>
                                                    <div className="flex items-center gap-1 shrink-0">
                                                        <Button
                                                            type="button"
                                                            size="sm"
                                                            variant={req.myTrustScore === 1 ? 'default' : 'outline'}
                                                            disabled={voteMutation.isPending || isMine}
                                                            onClick={() => handleVote(req, 1)}
                                                            className="h-6 px-2 text-[11px] gap-1"
                                                            title={isMine ? t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.') : undefined}
                                                        >
                                                            <ThumbsUp className="w-3 h-3" />
                                                            <span>+1</span>
                                                        </Button>
                                                        <Button
                                                            type="button"
                                                            size="sm"
                                                            variant={req.myTrustScore === -1 ? 'destructive' : 'outline'}
                                                            disabled={voteMutation.isPending || isMine}
                                                            onClick={() => handleVote(req, -1)}
                                                            className="h-6 px-2 text-[11px] gap-1"
                                                            title={isMine ? t('credit.selfVoteNotAllowed', 'Authors cannot vote on their own submission.') : undefined}
                                                        >
                                                            <ThumbsDown className="w-3 h-3" />
                                                            <span>-1</span>
                                                        </Button>
                                                    </div>
                                                </div>
                                            </div>
                                        );
                                    })}
                                </div>
                            )}
                        </div>
                    )
                    }
                </div >
            );
        }

        export function ModificationRequestsSection(props: ModificationRequestsSectionProps) {
            return (
                <ModificationRequestsContent
                    key={`${props.entityType}:${props.entityId}`}
                    {...props}
                />
            );
        }
