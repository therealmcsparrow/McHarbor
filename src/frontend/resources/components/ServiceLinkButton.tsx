// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { useTranslation } from 'react-i18next';
import { IconExternalLink } from '@tabler/icons-react';
import { Button } from '@resources/components/ui/Button';
import { Popover, PopoverContent, PopoverTrigger } from '@resources/components/ui/Popover';
import { useStackServiceLinks } from '@resources/hooks/useServiceLinks';
import type { ServiceLink } from '@resources/utils/service-links';

type ServiceLinkButtonProps = {
  links: ServiceLink[];
  className?: string;
};

/** Opens one service link directly, or a small menu when there are several. Renders nothing without links. */
export function ServiceLinkButton({ links, className }: ServiceLinkButtonProps) {
  const { t } = useTranslation('common');
  const [only] = links;
  if (!only) return null;

  // Rendered inside rows that navigate on click (ContainersPage's onRowClick).
  // Clicks in the portalled popover still bubble through React to that row.
  if (links.length === 1) {
    return (
      <Button
        asChild
        variant="ghost"
        size="icon-sm"
        className={className}
        aria-label={t('serviceLinks.openNamed', { name: only.name })}
        tooltip={t('serviceLinks.openNamed', { name: only.name })}
      >
        <a
          href={only.url}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={t('serviceLinks.openNamed', { name: only.name })}
          onClick={(e) => e.stopPropagation()}
        >
          <IconExternalLink className="size-3.5 text-primary" aria-hidden="true" />
        </a>
      </Button>
    );
  }

  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          className={className}
          aria-label={t('serviceLinks.openMenu', { count: links.length })}
          tooltip={t('serviceLinks.openMenu', { count: links.length })}
          onClick={(e) => e.stopPropagation()}
        >
          <IconExternalLink className="size-3.5 text-primary" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="end" className="w-64 p-1" onClick={(e) => e.stopPropagation()}>
        <ul className="flex flex-col">
          {links.map((link) => (
            <li key={link.url}>
              <a
                href={link.url}
                target="_blank"
                rel="noopener noreferrer"
                className="flex min-w-0 items-center gap-2 rounded-md px-2 py-1.5 text-sm hover:bg-accent focus-visible:bg-accent focus-visible:outline-none"
              >
                <IconExternalLink className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
                <span className="min-w-0 flex-1 truncate font-medium">{link.name}</span>
                <span className="max-w-28 min-w-0 truncate text-xs text-muted-foreground">{link.url}</span>
              </a>
            </li>
          ))}
        </ul>
      </PopoverContent>
    </Popover>
  );
}

/** The Open button of a Compose project: the links of all its containers, from the shared containers query. */
export function StackServiceLinks({ stackName }: { stackName: string }) {
  return <ServiceLinkButton links={useStackServiceLinks(stackName)} />;
}
