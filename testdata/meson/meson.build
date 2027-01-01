project('demo', 'c', version: '1.2.3', license: ['MIT', 'BSD-3-Clause'],
        default_options: ['warning_level=2'])
# dependency('comment')
message('dependency(\'embedded\')')
message('''dependency('multiline')''')
z = dependency('zlib', version: '>=1.2')
d = dependency(dep_name)
concat = dependency('dynamic' + suffix)
formatted = dependency(f'@prefix@-lib')
obj.dependency('method')
if get_option('ssl')
  ssl = dependency(
    'openssl',
    required: false,
    fallback: ['openssl', 'ssl_dep'],
  )
endif
