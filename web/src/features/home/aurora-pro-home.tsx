import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import type { StudioPageProps } from './studio-shared'
import { AuroraGlobe } from './aurora-pro-globe'
import { AuroraPosters } from './aurora-pro-posters'
import { AuroraProtocolDemo } from './aurora-pro-protocol'
import '@/styles/aurora-pro-home.css'

const models = [
  'Nano Banana Pro',
  'Nano Banana 2',
  'GPT Image 2',
  'Seedance 2',
  'Happy Horse',
  'Grok Imagine 1.5',
  'Gemini Omni Flash',
  'DeepSeek V4 Pro',
  'GPT-5.6 Sol',
  'Claude Fable 5',
]
export default function AuroraProHome(props: StudioPageProps) {
  const { t } = useTranslation()
  const destination = props.isAuthenticated ? '/dashboard' : '/sign-in'
  return (
    <div id="miao-home" className="miao-shell">
      <section
        aria-labelledby="ai12-hero-title"
        className="ai12-hero miao-original-frame"
      >
        <div
          aria-hidden="true"
          className="miao-frame-glow miao-frame-glow-right"
        />
        <div
          aria-hidden="true"
          className="miao-frame-glow miao-frame-glow-left"
        />
        <div className="ai12-hero-inner">
          <div className="ai12-hero-copy">
            <div className="original-label">
              {t(
                'Studio home · A little more clarity. A lot more possibility.'
              )}
            </div>
            <h1 id="ai12-hero-title">
              {t('Studio home · Space to think.')}
              <br />
              <span>{t('Studio home · Freedom to build.')}</span>
            </h1>
            <p>
              {t(
                'Studio home · Bring your services, access and everyday work into one beautifully clear workspace. Less to navigate. More to create.'
              )}
            </p>
            <div className="ai12-hero-actions">
              <Link className="ai12-action ai12-primary" to={destination}>
                {t(
                  props.isAuthenticated
                    ? 'Studio home · Open your workspace'
                    : 'Studio home · Sign in to begin'
                )}{' '}
                ↗
              </Link>
              <Link className="ai12-action" to="/pricing">
                探索服务 →
              </Link>
              {!props.isAuthenticated && props.canRegister && (
                <Link className="hero-register" to="/sign-up">
                  {t('Studio home · Create your account')}
                </Link>
              )}
            </div>
          </div>
          <div className="ai12-cloud-frame">
            <AuroraGlobe />
          </div>
        </div>
      </section>
      <section className="ai12-carousel">
        <div className="ai12-carousel-inner">
          <AuroraPosters models={models} />
          <div className="ai12-carousel-copy">
            <h3>{t('One API, thousands of models')}</h3>
            <p>{t('Explore chat, image, video and multimodal models.')}</p>
            <Link className="ai12-action" to="/pricing">
              {t('Model Square')} ↗
            </Link>
          </div>
        </div>
      </section>
      <section
        aria-labelledby="v3-space-title"
        className="v3-space v4-service-group"
      >
        <div className="v3-space-inner">
          <div className="v3-space-lead">
            <div>
              <p className="v3-space-label">
                {t('Studio home · THE EVERYDAY, ELEVATED')}
              </p>
              <h2 id="v3-space-title">
                {t('Studio home · Everything essential.')}
                <br />
                {t('Studio home · Nothing in your way.')}
              </h2>
            </div>
            <p>
              {t(
                'Studio home · Considered tools for the work you do every day.'
              )}
            </p>
          </div>
          <div className="v3-space-list">
            <Link aria-label="服务，各就其位，发现适合的服务" to="/pricing">
              <div
                aria-hidden="true"
                className="feature39-stage relative flex aspect-[4/3] max-h-96 w-full items-center justify-center overflow-hidden rounded-2xl border border-border/80 bg-gradient-to-b from-muted/50 via-muted/30 to-background"
              >
                <div
                  className="pointer-events-none absolute inset-0 opacity-[0.35] dark:opacity-[0.2]"
                  style={{
                    backgroundImage:
                      'radial-gradient(circle at 1px 1px, color-mix(in srgb,var(--muted-foreground) 12%,transparent) 1px, transparent 0)',
                    backgroundSize: '16px 16px',
                  }}
                />
                <div className="relative z-[1] flex h-full w-full items-center justify-center p-5 sm:p-6">
                  <div className="flex w-full max-w-[300px] flex-col items-center gap-3">
                    <div className="grid w-full grid-cols-3 gap-2">
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          OpenAI
                        </span>
                      </div>
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0.08s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          Claude
                        </span>
                      </div>
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0.16s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          Gemini
                        </span>
                      </div>
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0.24s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          DeepSeek
                        </span>
                      </div>
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0.32s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          Grok
                        </span>
                      </div>
                      <div
                        className="feature39-float flex items-center justify-center rounded-xl border border-border/70 bg-background/90 px-1.5 py-2.5 shadow-sm backdrop-blur-sm"
                        style={{ animationDelay: '0.4s' }}
                      >
                        <span className="truncate text-[10px] font-medium tracking-tight text-foreground/80">
                          Qwen
                        </span>
                      </div>
                    </div>
                    <div className="feature39-connector relative flex h-8 w-full items-center justify-center">
                      <div className="absolute inset-x-8 top-1/2 h-px bg-gradient-to-r from-transparent via-primary/30 to-transparent" />
                      <div className="relative flex size-7 items-center justify-center rounded-full border border-primary/20 bg-background shadow-sm">
                        <svg
                          aria-hidden="true"
                          className="lucide lucide-layers size-3.5 text-primary"
                          fill="none"
                          height="24"
                          stroke="currentColor"
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth="2"
                          viewBox="0 0 24 24"
                          width="24"
                          xmlns="http://www.w3.org/2000/svg"
                        >
                          <path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83z" />
                          <path d="M2 12a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 12" />
                          <path d="M2 17a1 1 0 0 0 .58.91l8.6 3.91a2 2 0 0 0 1.65 0l8.58-3.9A1 1 0 0 0 22 17" />
                        </svg>
                      </div>
                      <span className="feature39-beam absolute left-1/2 top-0 size-1.5 -translate-x-1/2 rounded-full bg-primary" />
                    </div>
                    <div className="feature39-api-card w-full rounded-2xl border border-primary/20 bg-background p-3 shadow-md shadow-primary/5">
                      <div className="mb-2 flex items-center gap-2">
                        <span className="flex size-6 items-center justify-center rounded-lg bg-primary/10">
                          <svg
                            aria-hidden="true"
                            className="lucide lucide-route size-3.5 text-primary"
                            fill="none"
                            height="24"
                            stroke="currentColor"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            strokeWidth="2"
                            viewBox="0 0 24 24"
                            width="24"
                            xmlns="http://www.w3.org/2000/svg"
                          >
                            <circle cx="6" cy="19" r="3" />
                            <path d="M9 19h8.5a3.5 3.5 0 0 0 0-7h-11a3.5 3.5 0 0 1 0-7H15" />
                            <circle cx="18" cy="5" r="3" />
                          </svg>
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="text-[11px] font-semibold tracking-tight">
                            Unified API
                          </p>
                          <p className="truncate font-mono text-[10px] text-muted-foreground">
                            /v1/chat/completions
                          </p>
                        </div>
                        <span className="relative flex size-2">
                          <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400/60 opacity-75" />
                          <span className="relative inline-flex size-2 rounded-full bg-emerald-500" />
                        </span>
                      </div>
                      <div className="flex gap-1">
                        <span className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground">
                          gpt-5.6-sol
                        </span>
                        <span className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground">
                          claude-fable-5
                        </span>
                        <span className="rounded-md bg-muted px-1.5 py-0.5 font-mono text-[9px] text-muted-foreground">
                          …
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
              <h3>{t('Studio home · A place for your services')}</h3>
              <p>
                {t(
                  'Studio home · Compare available models and pricing before you make your next connection.'
                )}
              </p>
              <span className="v3-space-action">
                {t('Studio home · Browse the catalogue')}
                <b aria-hidden="true">↗</b>
              </span>
            </Link>
            <Link aria-label="访问，有条不紊，整理访问与权限" to={destination}>
              <div
                aria-hidden="true"
                className="feature39-stage relative flex aspect-[4/3] max-h-96 w-full items-center justify-center overflow-hidden rounded-2xl border border-border/80 bg-gradient-to-b from-muted/50 via-muted/30 to-background"
              >
                <div
                  className="pointer-events-none absolute inset-0 opacity-[0.35] dark:opacity-[0.2]"
                  style={{
                    backgroundImage:
                      'radial-gradient(circle at 1px 1px, color-mix(in srgb,var(--muted-foreground) 12%,transparent) 1px, transparent 0)',
                    backgroundSize: '16px 16px',
                  }}
                />
                <div className="relative z-[1] flex h-full w-full items-center justify-center p-5 sm:p-6">
                  <div className="flex w-full max-w-[280px] flex-col gap-3">
                    <div className="feature39-float mx-auto flex items-center gap-2 rounded-full border border-border/80 bg-background px-3 py-1.5 shadow-sm">
                      <svg
                        aria-hidden="true"
                        className="lucide lucide-zap size-3 text-primary"
                        fill="none"
                        height="24"
                        stroke="currentColor"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth="2"
                        viewBox="0 0 24 24"
                        width="24"
                        xmlns="http://www.w3.org/2000/svg"
                      >
                        <path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z" />
                      </svg>
                      <span className="text-[11px] font-medium">Request</span>
                    </div>
                    <div className="relative flex items-stretch gap-3">
                      <div className="absolute left-1/2 top-2 bottom-2 w-px -translate-x-1/2 bg-border" />
                      <div className="relative z-[1] flex w-full flex-col gap-2.5">
                        <div className="feature39-channel-fail rounded-2xl border border-destructive/25 bg-background/95 p-3 shadow-sm">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="flex size-6 items-center justify-center rounded-full bg-destructive/10">
                                <svg
                                  aria-hidden="true"
                                  className="lucide lucide-x size-3 text-destructive"
                                  fill="none"
                                  height="24"
                                  stroke="currentColor"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                  strokeWidth="2"
                                  viewBox="0 0 24 24"
                                  width="24"
                                  xmlns="http://www.w3.org/2000/svg"
                                >
                                  <path d="M18 6 6 18" />
                                  <path d="m6 6 12 12" />
                                </svg>
                              </span>
                              <div>
                                <p className="text-[11px] font-semibold">
                                  Channel A
                                </p>
                                <p className="text-[10px] text-destructive/80">
                                  timeout
                                </p>
                              </div>
                            </div>
                            <span className="rounded-full bg-destructive/10 px-2 py-0.5 text-[9px] font-medium text-destructive">
                              fail
                            </span>
                          </div>
                        </div>
                        <div className="feature39-switch-hint flex items-center justify-center gap-1.5 text-[10px] text-muted-foreground">
                          <svg
                            aria-hidden="true"
                            className="lucide lucide-route size-3 text-primary"
                            fill="none"
                            height="24"
                            stroke="currentColor"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            strokeWidth="2"
                            viewBox="0 0 24 24"
                            width="24"
                            xmlns="http://www.w3.org/2000/svg"
                          >
                            <circle cx="6" cy="19" r="3" />
                            <path d="M9 19h8.5a3.5 3.5 0 0 0 0-7h-11a3.5 3.5 0 0 1 0-7H15" />
                            <circle cx="18" cy="5" r="3" />
                          </svg>
                          <span>auto failover · 12ms</span>
                        </div>
                        <div className="feature39-channel-ok rounded-2xl border border-emerald-500/30 bg-background/95 p-3 shadow-sm shadow-emerald-500/5">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="flex size-6 items-center justify-center rounded-full bg-emerald-500/10">
                                <svg
                                  aria-hidden="true"
                                  className="lucide lucide-check size-3 text-emerald-600 dark:text-emerald-400"
                                  fill="none"
                                  height="24"
                                  stroke="currentColor"
                                  strokeLinecap="round"
                                  strokeLinejoin="round"
                                  strokeWidth="2"
                                  viewBox="0 0 24 24"
                                  width="24"
                                  xmlns="http://www.w3.org/2000/svg"
                                >
                                  <path d="M20 6 9 17l-5-5" />
                                </svg>
                              </span>
                              <div>
                                <p className="text-[11px] font-semibold">
                                  Channel B
                                </p>
                                <p className="text-[10px] text-emerald-600/90 dark:text-emerald-400/90">
                                  200 OK · 186ms
                                </p>
                              </div>
                            </div>
                            <span className="rounded-full bg-emerald-500/10 px-2 py-0.5 text-[9px] font-medium text-emerald-700 dark:text-emerald-400">
                              live
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>
                  </div>
                </div>
              </div>
              <h3>{t('Studio home · Access, thoughtfully organised')}</h3>
              <p>
                {t(
                  'Studio home · Keep your access keys and their permissions together in your own workspace.'
                )}
              </p>
              <span className="v3-space-action">
                {t('Studio home · Manage your access')}
                <b aria-hidden="true">↗</b>
              </span>
            </Link>
            <Link aria-label="记录，清楚可循，了解每一次使用" to={destination}>
              <div
                aria-hidden="true"
                className="feature39-stage relative flex aspect-[4/3] max-h-96 w-full items-center justify-center overflow-hidden rounded-2xl border border-border/80 bg-gradient-to-b from-muted/50 via-muted/30 to-background"
              >
                <div
                  className="pointer-events-none absolute inset-0 opacity-[0.35] dark:opacity-[0.2]"
                  style={{
                    backgroundImage:
                      'radial-gradient(circle at 1px 1px, color-mix(in srgb,var(--muted-foreground) 12%,transparent) 1px, transparent 0)',
                    backgroundSize: '16px 16px',
                  }}
                />
                <div className="relative z-[1] flex h-full w-full items-center justify-center p-5 sm:p-6">
                  <div className="feature39-bill w-full max-w-[260px] rounded-2xl border border-border/80 bg-background/95 p-4 shadow-lg shadow-black/[0.03] backdrop-blur-sm dark:shadow-black/20">
                    <div className="mb-4 flex items-start justify-between gap-3">
                      <div className="flex items-center gap-2">
                        <span className="flex size-8 items-center justify-center rounded-xl bg-primary/10">
                          <svg
                            aria-hidden="true"
                            className="lucide lucide-wallet size-4 text-primary"
                            fill="none"
                            height="24"
                            stroke="currentColor"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                            strokeWidth="2"
                            viewBox="0 0 24 24"
                            width="24"
                            xmlns="http://www.w3.org/2000/svg"
                          >
                            <path d="M19 7V4a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h15a1 1 0 0 1 1 1v4h-3a2 2 0 0 0 0 4h3a1 1 0 0 0 1-1v-2a1 1 0 0 0-1-1" />
                            <path d="M3 5v14a2 2 0 0 0 2 2h15a1 1 0 0 0 1-1v-4" />
                          </svg>
                        </span>
                        <div>
                          <p className="text-[11px] font-semibold tracking-tight">
                            Usage
                          </p>
                          <p className="text-[10px] text-muted-foreground">
                            quota · 30d
                          </p>
                        </div>
                      </div>
                      <div className="text-right">
                        <p className="feature39-num font-mono text-sm font-semibold tracking-tight">
                          12,480
                        </p>
                        <p className="text-[10px] text-muted-foreground">
                          tokens
                        </p>
                      </div>
                    </div>
                    <div className="relative mb-4 h-2 overflow-hidden rounded-full bg-muted">
                      <div className="feature39-main-bar absolute inset-y-0 left-0 rounded-full bg-gradient-to-r from-primary/70 to-primary" />
                      <div className="absolute top-1/2 right-[28%] z-[1] h-3 w-0.5 -translate-y-1/2 rounded-full bg-foreground/50" />
                    </div>
                    <div className="space-y-2.5">
                      <div className="flex items-center gap-2.5">
                        <span className="w-12 shrink-0 text-[10px] text-muted-foreground">
                          User
                        </span>
                        <div className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                          <div
                            className="feature39-row-bar h-full rounded-full bg-primary/55"
                            style={{ width: '62%', animationDelay: '0s' }}
                          />
                        </div>
                        <span className="w-7 shrink-0 text-right font-mono text-[10px] text-muted-foreground">
                          62%
                        </span>
                      </div>
                      <div className="flex items-center gap-2.5">
                        <span className="w-12 shrink-0 text-[10px] text-muted-foreground">
                          Token
                        </span>
                        <div className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                          <div
                            className="feature39-row-bar h-full rounded-full bg-primary/55"
                            style={{ width: '48%', animationDelay: '0.12s' }}
                          />
                        </div>
                        <span className="w-7 shrink-0 text-right font-mono text-[10px] text-muted-foreground">
                          48%
                        </span>
                      </div>
                      <div className="flex items-center gap-2.5">
                        <span className="w-12 shrink-0 text-[10px] text-muted-foreground">
                          Channel
                        </span>
                        <div className="h-1.5 min-w-0 flex-1 overflow-hidden rounded-full bg-muted">
                          <div
                            className="feature39-row-bar h-full rounded-full bg-primary/55"
                            style={{ width: '81%', animationDelay: '0.24s' }}
                          />
                        </div>
                        <span className="w-7 shrink-0 text-right font-mono text-[10px] text-muted-foreground">
                          81%
                        </span>
                      </div>
                    </div>
                    <div className="mt-4 flex items-center gap-1.5 border-t border-border/60 pt-3 text-[10px] text-muted-foreground">
                      <svg
                        aria-hidden="true"
                        className="lucide lucide-activity size-3 text-primary/80"
                        fill="none"
                        height="24"
                        stroke="currentColor"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth="2"
                        viewBox="0 0 24 24"
                        width="24"
                        xmlns="http://www.w3.org/2000/svg"
                      >
                        <path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2" />
                      </svg>
                      <span>realtime billing · transparent</span>
                    </div>
                  </div>
                </div>
              </div>
              <h3>{t('Studio home · Make room for clarity')}</h3>
              <p>
                {t(
                  'Studio home · Review usage and account activity with the details that matter to your work.'
                )}
              </p>
              <span className="v3-space-action">
                {t('Studio home · Understand your activity')}
                <b aria-hidden="true">↗</b>
              </span>
            </Link>
          </div>
        </div>
      </section>
      <AuroraProtocolDemo />
      <section
        className="dark relative h-full overflow-hidden bg-background py-32 text-foreground"
        id="steps"
      >
        <div className="relative z-20 container flex h-full flex-col items-center justify-center gap-10">
          <p className="text-sm font-medium tracking-widest text-muted-foreground uppercase">
            {t('Three steps to connect')}
          </p>
          <h2 className="text-center text-4xl font-semibold tracking-tighter md:text-5xl lg:text-7xl">
            {t('Connect a model in five minutes')}
          </h2>
          <p className="max-w-2xl text-center text-muted-foreground">
            {t('From creating a key to your first request.')}
          </p>
          <div className="relative grid w-full grid-cols-1 md:grid-cols-3">
            <div className="relative space-y-5 border p-10">
              <h3 className="text-xl font-semibold tracking-tighter">
                注册账号
              </h3>
              <p className="text-muted-foreground">
                {t('Create an account and generate an API key in the console.')}
              </p>
              <div className="absolute right-1/2 -bottom-5 z-10 flex size-10 translate-x-1/2 rotate-90 items-center justify-center gap-2 rounded-full border bg-background md:top-1/2 md:-right-5 md:translate-x-0 md:-translate-y-1/2 md:rotate-0">
                <svg
                  aria-hidden="true"
                  className="lucide lucide-arrow-right size-6"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M5 12h14" />
                  <path d="m12 5 7 7-7 7" />
                </svg>
              </div>
            </div>
            <div className="relative space-y-5 border p-10">
              <h3 className="text-xl font-semibold tracking-tighter">
                {t('Set the endpoint')}
              </h3>
              <p className="text-muted-foreground">
                {t("Point your client's base_url to this site's API endpoint.")}
              </p>
              <div className="absolute right-1/2 -bottom-5 z-10 flex size-10 translate-x-1/2 rotate-90 items-center justify-center gap-2 rounded-full border bg-background md:top-1/2 md:-right-5 md:translate-x-0 md:-translate-y-1/2 md:rotate-0">
                <svg
                  aria-hidden="true"
                  className="lucide lucide-arrow-right size-6"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M5 12h14" />
                  <path d="m12 5 7 7-7 7" />
                </svg>
              </div>
            </div>
            <div className="relative space-y-5 border p-10">
              <h3 className="text-xl font-semibold tracking-tighter">
                开始调用
              </h3>
              <p className="text-muted-foreground">
                {t(
                  'Choose an available model, send a request and review the logs.'
                )}
              </p>
            </div>
            <div className="absolute left-0 z-10 h-full w-10 bg-gradient-to-r from-background to-transparent" />
            <div className="absolute right-0 z-10 h-full w-10 bg-gradient-to-l from-background to-transparent" />
          </div>
        </div>
        <div className="absolute inset-0 flex h-full w-full items-center justify-center [mask-repeat:no-repeat] [mask-size:40px] dark bg-background text-foreground">
          <img
            src="/themes/aurora-white-pro/steps-beams.svg"
            alt=""
            loading="lazy"
            className="absolute h-full w-full object-contain"
          />
        </div>
      </section>
      <section className="py-16 md:py-24" id="integrations">
        <div className="container">
          <div className="mb-8 flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
            <div>
              <h2 className="text-left text-3xl font-semibold tracking-tight">
                {t('Available integrations')}
              </h2>
              <p className="mt-2 max-w-2xl text-sm text-muted-foreground md:text-base">
                {t(
                  'Connect a popular open-source client with your API endpoint and key.'
                )}
              </p>
            </div>
          </div>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/CherryHQ/cherry-studio"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="Cherry Studio"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-1.svg"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                Cherry Studio
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                桌面端 AI
                生产力工作室，支持多智能体与数百种助手，统一接入主流大模型。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/Chevey339/kelivo"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="Kelivo"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-2.webp"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                Kelivo
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                基于 Flutter 的跨平台 LLM 聊天客户端，同时覆盖手机与桌面。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/rikkahub/rikkahub"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="RikkaHub"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-3.webp"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                RikkaHub
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                Android 多模型 LLM 客户端，方便在移动端切换与管理多家服务商。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/chatboxai/chatbox"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="ChatBox"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-4.webp"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                ChatBox
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                功能完善的跨平台 AI 客户端，开箱即用，适合日常对话与办公场景。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/DEEIX-AI/DEEIX-Chat"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="DEEIX-Chat"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-5.webp"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                DEEIX-Chat
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                企业级 AI 工作区，覆盖模型路由、多模态对话、文件工具与运营计费。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/SillyTavern/SillyTavern"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="SillyTavern"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-6.svg"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                SillyTavern
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                面向高阶用户的 LLM 前端，深度角色扮演与扩展能力见长。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/open-webui/open-webui"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="Open WebUI"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-7.svg"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                Open WebUI
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                友好的 Web 对话界面，原生支持 Ollama 与 OpenAI 兼容 API。
              </div>
            </a>
            <a
              className="group flex min-h-[148px] flex-col items-start rounded-xl border bg-background p-5 shadow-sm transition hover:border-primary/30 hover:shadow-md"
              href="https://github.com/lobehub/lobe-chat"
              rel="noopener noreferrer"
              target="_blank"
            >
              <div className="mb-4 flex w-full items-start justify-between gap-2">
                <div className="flex size-10 items-center justify-center overflow-hidden rounded-lg border border-border/60 bg-muted/50 p-1.5">
                  <img
                    alt="LobeChat"
                    className="size-8 object-contain"
                    height="32"
                    loading="lazy"
                    src="/themes/aurora-white-pro/client-8.svg"
                    width="32"
                  />
                </div>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-external-link size-3.5 shrink-0 text-muted-foreground opacity-0 transition group-hover:opacity-100"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 3h6v6" />
                  <path d="M10 14 21 3" />
                  <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
                </svg>
              </div>
              <div className="mb-1.5 text-base font-medium tracking-tight">
                LobeChat
              </div>
              <div className="text-xs leading-relaxed text-muted-foreground">
                现代化开源 AI 聊天框架，插件与 Agent 生态丰富，可私有化部署。
              </div>
            </a>
          </div>
        </div>
      </section>
      <section
        aria-labelledby="miao-console-title"
        className="miao-console-stage"
        id="today"
      >
        <div className="desk-frame">
          <div className="console-copy">
            <p>{t('Studio home · Your next chapter')}</p>
            <h2 id="miao-console-title">
              <span>{t('A good beginning')}</span>
              <wbr />
              <span>{t('starts with a clear space.')}</span>
            </h2>
            <p>
              {t(
                'Studio home · One place to return to. More room to move forward.'
              )}
            </p>
            <nav aria-label="账户入口" className="console-actions">
              <Link
                className="console-primary"
                data-slot="button"
                to={destination}
                role="link"
                tabIndex={0}
              >
                {t(
                  props.isAuthenticated
                    ? 'Studio home · Open your workspace'
                    : 'Studio home · Sign in to begin'
                )}
                <svg
                  aria-hidden="true"
                  className="lucide lucide-arrow-right"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M5 12h14" />
                  <path d="m12 5 7 7-7 7" />
                </svg>
              </Link>
              {!props.isAuthenticated && props.canRegister && (
                <Link className="console-register" to="/sign-up">
                  {t('Studio home · Create your account')}
                  <svg
                    aria-hidden="true"
                    className="lucide lucide-arrow-up-right"
                    fill="none"
                    height="24"
                    stroke="currentColor"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    strokeWidth="2"
                    viewBox="0 0 24 24"
                    width="24"
                    xmlns="http://www.w3.org/2000/svg"
                  >
                    <path d="M7 7h10v10" />
                    <path d="M7 17 17 7" />
                  </svg>
                </Link>
              )}
            </nav>
          </div>
          <div className="aurora-workspace">
            <div className="aurora-window-heading">
              <div className="studio-brand">
                <img
                  alt=""
                  decoding="async"
                  height="24"
                  src={props.logo || undefined}
                  width="24"
                />
                <span>{props.systemName}</span>
              </div>
              <span
                className="console-badge"
                data-slot="badge"
                data-variant="secondary"
              >
                {t('Studio home · Your starting point')}
              </span>
            </div>
            <div className="aurora-window-body">
              <aside aria-hidden="true" className="aurora-window-rail">
                <svg
                  aria-hidden="true"
                  className="lucide lucide-layout-grid"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <rect height="7" rx="1" width="7" x="3" y="3" />
                  <rect height="7" rx="1" width="7" x="14" y="3" />
                  <rect height="7" rx="1" width="7" x="14" y="14" />
                  <rect height="7" rx="1" width="7" x="3" y="14" />
                </svg>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-blocks"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M10 22V7a1 1 0 0 0-1-1H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5a1 1 0 0 0-1-1H2" />
                  <rect height="8" rx="1" width="8" x="14" y="2" />
                </svg>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-key-round"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" />
                  <circle cx="16.5" cy="7.5" fill="currentColor" r=".5" />
                </svg>
                <svg
                  aria-hidden="true"
                  className="lucide lucide-command"
                  fill="none"
                  height="24"
                  stroke="currentColor"
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  strokeWidth="2"
                  viewBox="0 0 24 24"
                  width="24"
                  xmlns="http://www.w3.org/2000/svg"
                >
                  <path d="M15 6v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3V6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3" />
                </svg>
              </aside>
              <div className="aurora-window-main">
                <div className="aurora-window-greeting">
                  <h3>{t('Studio home · What will you create today?')}</h3>
                  <p className="console-window-description">
                    {t(
                      'Studio home · Start with the essentials. Make the rest your own.'
                    )}
                  </p>
                </div>
                <div className="aurora-shortcuts">
                  <Link
                    className="aurora-shortcut"
                    data-slot="button"
                    to="/pricing"
                    role="link"
                    tabIndex={0}
                  >
                    <span className="studio-icon">
                      <svg
                        aria-hidden="true"
                        className="lucide lucide-blocks"
                        fill="none"
                        height="24"
                        stroke="currentColor"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth="2"
                        viewBox="0 0 24 24"
                        width="24"
                        xmlns="http://www.w3.org/2000/svg"
                      >
                        <path d="M10 22V7a1 1 0 0 0-1-1H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5a1 1 0 0 0-1-1H2" />
                        <rect height="8" rx="1" width="8" x="14" y="2" />
                      </svg>
                    </span>
                    <span>
                      {t('Studio home · Discover services')}
                      <small>
                        {t(
                          'Studio home · Find the right fit for your next idea'
                        )}
                      </small>
                    </span>
                    <svg
                      aria-hidden="true"
                      className="lucide lucide-arrow-up-right"
                      fill="none"
                      height="24"
                      stroke="currentColor"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      strokeWidth="2"
                      viewBox="0 0 24 24"
                      width="24"
                      xmlns="http://www.w3.org/2000/svg"
                    >
                      <path d="M7 7h10v10" />
                      <path d="M7 17 17 7" />
                    </svg>
                  </Link>
                  <Link
                    className="aurora-shortcut"
                    data-slot="button"
                    to={destination}
                    role="link"
                    tabIndex={0}
                  >
                    <span className="studio-icon">
                      <svg
                        aria-hidden="true"
                        className="lucide lucide-layout-grid"
                        fill="none"
                        height="24"
                        stroke="currentColor"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        strokeWidth="2"
                        viewBox="0 0 24 24"
                        width="24"
                        xmlns="http://www.w3.org/2000/svg"
                      >
                        <rect height="7" rx="1" width="7" x="3" y="3" />
                        <rect height="7" rx="1" width="7" x="14" y="3" />
                        <rect height="7" rx="1" width="7" x="14" y="14" />
                        <rect height="7" rx="1" width="7" x="3" y="14" />
                      </svg>
                    </span>
                    <span>
                      {t('Studio home · Open your workspace')}
                      <small>
                        {t('Studio home · Everything you need, in one place')}
                      </small>
                    </span>
                    <svg
                      aria-hidden="true"
                      className="lucide lucide-arrow-up-right"
                      fill="none"
                      height="24"
                      stroke="currentColor"
                      strokeLinecap="round"
                      strokeLinejoin="round"
                      strokeWidth="2"
                      viewBox="0 0 24 24"
                      width="24"
                      xmlns="http://www.w3.org/2000/svg"
                    >
                      <path d="M7 7h10v10" />
                      <path d="M7 17 17 7" />
                    </svg>
                  </Link>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  )
}
