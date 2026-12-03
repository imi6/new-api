/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Link } from '@tanstack/react-router'
import { ArrowLeft, CircleHelp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { SectionPageLayout } from '@/components/layout'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

export function SubsiteSetupGuide() {
  const { t } = useTranslation()

  return (
    <SectionPageLayout stackActionsOnMobile>
      <SectionPageLayout.Title>
        {t('Subsite setup guide')}
      </SectionPageLayout.Title>
      <SectionPageLayout.Actions>
        <Button variant='outline' render={<Link to='/my-subsite' />}>
          <ArrowLeft aria-hidden='true' />
          {t('Back to My subsite')}
        </Button>
      </SectionPageLayout.Actions>
      <SectionPageLayout.Content>
        <article className='mx-auto flex w-full max-w-7xl flex-col gap-4'>
          <Card>
            <CardContent className='px-4 py-1 sm:px-6'>
              <ol className='marker:text-primary list-decimal space-y-6 ps-5 marker:font-semibold'>
                <li className='space-y-2 ps-2'>
                  <h3 className='text-base font-semibold'>
                    {t('Check opening eligibility')}
                  </h3>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Only principal from successful main-site recharges and redemption code credits count toward the threshold.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Your application fee is waived automatically when you reach the threshold. If your total is below the threshold and paid applications are available, you can pay from your platform balance.'
                    )}
                  </p>
                </li>
                <li className='space-y-2 ps-2'>
                  <h3 className='text-base font-semibold'>
                    {t('Submit application')}
                  </h3>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Enter your site name and subdomain prefix. You can also add contact details and a reason for applying. Check the result under My subsite. If automatic approval is enabled, eligible applications can be approved immediately.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'The application fee is returned to your balance if the application is rejected or withdrawn.'
                    )}
                  </p>
                </li>
                <li className='space-y-2 ps-2'>
                  <h3 className='text-base font-semibold'>
                    {t('Bind a domain')}
                  </h3>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'After approval, open Domains and select Bind a domain. Enter a domain you control, such as api.example.com, then select Get DNS records.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'At your DNS provider, add the records shown by the wizard. Copy the exact names and values. If you use Cloudflare, set the routing record to DNS only during verification.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Use the DNS method offered by the wizard. A shared CNAME or direct IP addresses require a TXT record. If a dedicated CNAME is offered, that record also verifies domain ownership.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Select Verify DNS after the records propagate, then select Verify HTTPS. The domain becomes active once ownership, DNS routing, HTTPS, and platform routing are verified. You can then set it as your primary domain.'
                    )}
                  </p>
                </li>
                <li className='space-y-2 ps-2'>
                  <h3 className='text-base font-semibold'>
                    {t('Get your subsite ready for users')}
                  </h3>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'New custom domains go live on active or pending subsites after all four checks pass. A pending subsite opens automatically at the same time.'
                    )}
                  </p>
                  <p className='text-muted-foreground leading-relaxed'>
                    {t(
                      'Review your site name, logo, and contact details under Branding. Check the enabled groups and their prices under Group pricing. Open the published HTTPS address to check the site and its registration options before sharing it.'
                    )}
                  </p>
                </li>
              </ol>
            </CardContent>
          </Card>
          <Alert role='note'>
            <CircleHelp aria-hidden='true' />
            <AlertTitle>{t('Domain verification still pending?')}</AlertTitle>
            <AlertDescription>
              {t(
                'If DNS verification is pending, check your record names and values and allow time for propagation. If DNS is verified but HTTPS or routing stays pending, retry the check. If it still fails, send the domain and verification status to platform support.'
              )}
            </AlertDescription>
          </Alert>
        </article>
      </SectionPageLayout.Content>
    </SectionPageLayout>
  )
}
