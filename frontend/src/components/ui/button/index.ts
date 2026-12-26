import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Button } from './Button.vue'

export const buttonVariants = cva(
  'inline-flex shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-md border border-transparent font-medium transition-colors select-none disabled:pointer-events-none [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*=size-])]:size-4',
  {
    variants: {
      variant: {
        default:
          'bg-primary text-primary-foreground hover:bg-primary/88 disabled:bg-track disabled:text-muted-foreground',
        outline:
          'border-edge bg-card text-foreground hover:bg-muted aria-expanded:bg-accent aria-pressed:border-primary aria-pressed:bg-accent disabled:opacity-50',
        ghost:
          'text-primary hover:bg-accent aria-expanded:bg-accent disabled:opacity-50',
      },
      size: {
        default: 'h-11 px-4.5 text-[15px]',
        sm: 'h-8 px-2 text-sm',
        md: 'h-9 px-3 text-sm',
        icon: 'size-8',
        'icon-sm': 'size-7',
        'icon-lg': 'size-11',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
)
export type ButtonVariants = VariantProps<typeof buttonVariants>
